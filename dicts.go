package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"
)

// Store of StarDict dictionaries (TASK-55, PC-020). A dictionary is data, not code, so -
// as with fonts (PC-018) - the reader does not ask about every change; what remains is consent
// solely from the reader (?dicts_allowed=1), sha256, hard limits and validation.
//
// One version = one normalized ZIP archive <data>/dicts/<sha256>.zip
// with a single root directory (the dictionary name). The server accepts zip, tar.gz,
// tar.bz2, tar.zst and tar (KOReader distributes dictionaries in all of them), checks that
// it is StarDict (.ifo + .idx + .dict[.dz]), and always hands the reader a ZIP, which the plugin
// installer already knows how to unpack (libarchive in KOReader).
//
// NOTE: only known dictionary file types are kept (dictKeepExt), the rest is
// skipped. KOReader executes <dictionary>.lua lying next to .ifo as code
// (fix_html_func), and code may be installed only with confirmation on the reader
// (PC-004) - there is none here, so it would get through only this way.

const (
	dictMaxZip      = 300 << 20 // normalized ZIP of one dictionary
	dictMaxUnpacked = 1500 << 20
	dictMaxFiles    = 5000
	dictMaxCount    = 300 // versions in the store
	dictMaxPath     = 200
	dictMaxDepth    = 6
	dictMaxSyncSize = 150 << 20 // download limit per sync - enforced by the plugin

	// TASK-68.3: limits counted on EVERY archive entry, including skipped ones.
	dictMaxEntries = dictMaxFiles + 1000 // all entries (with directories and tar headers)
	dictMaxZipDir  = 8 << 20             // ZIP central directory (archive/zip keeps it in memory)
	// dictMaxStream: a hard limit of bytes from the decompressor in one pass - the size of
	// the files plus headroom for tar headers and padding; it aborts regardless of headers.
	dictMaxStream = dictMaxUnpacked + 64<<20
)

// dictTmpMaxAge: a working file in dicts/.tmp older than this no longer belongs to any
// operation (download has dictFetchTimeout, processing dictProcessTimeout) - it is a
// leftover of an interrupted process and goes away on the next use of the directory.
const dictTmpMaxAge = time.Hour

type DictFile struct {
	SHA256    string    `json:"sha256"`
	Name      string    `json:"name"`                 // directory on the reader: data/dict/koligilo/<Name>
	Title     string    `json:"title"`                // bookname from .ifo (what the user sees in KOReader)
	Words     int64     `json:"words"`                // wordcount from .ifo (0 = none)
	Size      int64     `json:"size"`                 // ZIP size
	Unpacked  int64     `json:"unpacked"`             // size after unpacking (space on the reader)
	Dropped   int       `json:"dropped,omitempty"`    // skipped non-dictionary files (incl. .lua)
	Source    string    `json:"source"`               // upload | catalog
	SourceRef string    `json:"source_ref,omitempty"` // catalog entry id
	Approved  bool      `json:"approved"`
	Added     time.Time `json:"added"`
	Active    bool      `json:"active,omitempty"` // response only: this version goes to readers
}

// InstalledDict - an inventory entry of dictionaries managed by koligilo on the reader.
type InstalledDict struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

// DictReport - the "dicts" field in POST /api/v1/sync.
type DictReport struct {
	Installed []InstalledDict `json:"installed"`
}

var dictNameRe = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{M}\p{N}\p{Ps}\p{Pe} ._+()'&,\-・·]{0,95}$`)

// checkDictName: the directory name on the reader - no paths, leading and trailing
// dots, or slashes; letters of any script along with combining marks (Thai, Chinese, Arabic dictionaries...).
func checkDictName(name string) error {
	if !dictNameRe.MatchString(name) || strings.Contains(name, "..") ||
		strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") || strings.Contains(name, "  ") {
		return errors.New("zła nazwa słownika — litery, cyfry, spacja, nawiasy i . _ + ' & , - ・ ·, do 96 znaków, bez „..” i bez kropki lub spacji na końcu")
	}
	return nil
}

// dictNameRune: whether a character may be in a dictionary name (the class from dictNameRe after
// the first character). A single source of truth for sanitizeDictName.
func dictNameRune(r rune) bool {
	if unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.Ps, unicode.Pe) {
		return true
	}
	return strings.ContainsRune(" ._+()'&,-・·", r)
}

// sanitizeDictName turns arbitrary text (a file name, bookname) into a valid
// directory name. Every character outside dictNameRe (also #, ;, $, %, symbols,
// emoji - TASK-70) is replaced with a space, and the result always passes
// checkDictName or is empty.
func sanitizeDictName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if dictNameRune(r) {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	for strings.Contains(out, "..") {
		out = strings.ReplaceAll(out, "..", ".")
	}
	// The first character must be a letter or a digit.
	out = strings.TrimLeftFunc(out, func(r rune) bool { return !unicode.In(r, unicode.L, unicode.N) })
	out = strings.Trim(out, ". ")
	for utf8.RuneCountInString(out) > 96 {
		_, n := utf8.DecodeLastRuneInString(out)
		out = strings.TrimRight(out[:len(out)-n], ". ")
	}
	if checkDictName(out) != nil {
		return ""
	}
	return out
}

type badDict struct{ error }

func dictErr(format string, a ...any) error { return &badDict{fmt.Errorf(format, a...)} }

func dictLimitErr() error {
	return dictErr("słownik po rozpakowaniu przekracza limit (%d MB albo %d plików)", dictMaxUnpacked>>20, dictMaxFiles)
}

func dictZipTooBig() error { return dictErr("słownik po spakowaniu przekracza %d MB", dictMaxZip>>20) }

// dictWrap: an entry read error. Our own (limit, time) pass through unchanged,
// the rest we describe with a format whose last verb (%v) receives err.
func dictWrap(err error, format string, a ...any) error {
	var bd *badDict
	if errors.As(err, &bd) {
		return bd
	}
	return dictErr(format, append(a, err)...)
}

// dictBudget: a byte counter from the decompressor shared by one pass over the archive,
// with a hard limit and a context check (time limit).
type dictBudget struct {
	ctx  context.Context
	left int64
}

func (b *dictBudget) check() error {
	if b.ctx.Err() != nil {
		return dictErr("przetwarzanie słownika trwało za długo albo zostało przerwane")
	}
	return nil
}

// budgetReader counts the bytes passing through the decompressor and aborts when there are
// more than the budget - also when skipping skipped tar entries.
type budgetReader struct {
	r io.Reader
	b *dictBudget
}

func (br *budgetReader) Read(p []byte) (int, error) {
	if err := br.b.check(); err != nil {
		return 0, err
	}
	if int64(len(p)) > br.b.left+1 {
		p = p[:br.b.left+1]
	}
	n, err := br.r.Read(p)
	br.b.left -= int64(n)
	if br.b.left < 0 {
		return n, dictLimitErr()
	}
	return n, err
}

// --- reading archives ---

// archEntry is one file from the archive after name cleaning.
type archEntry struct {
	name string
	size int64
}

type archWalker func(fn func(name string, size int64, r io.Reader) error) error

// cleanArchivePath: a relative path without '..', backslashes and control bytes.
// Returns "" for entries to skip (directories, system junk).
func cleanArchivePath(raw string) (string, bool, error) {
	if raw == "" || strings.ContainsAny(raw, "\\\x00") || strings.HasPrefix(raw, "/") || len(raw) > dictMaxPath*2 {
		return "", false, dictErr("niedozwolona ścieżka w archiwum: %q", clip(raw, 80))
	}
	p := strings.TrimPrefix(raw, "./")
	p = strings.TrimSuffix(p, "/")
	if p == "" || p == "." {
		return "", true, nil
	}
	parts := strings.Split(p, "/")
	skip := false
	for _, e := range parts {
		if e == "" || e == ".." || e == "." {
			return "", false, dictErr("niedozwolona ścieżka w archiwum: %q", clip(raw, 80))
		}
		// Readers keep data on FAT/exFAT/NTFS: there a trailing dot or space is
		// trimmed ("x.lua." -> "x.lua"), and the characters :*?"<>| are forbidden or replaced.
		// We reject such names so that the extension filter sees what will land on the disk.
		if strings.HasSuffix(e, ".") || strings.HasSuffix(e, " ") || strings.ContainsAny(e, `:*?"<>|`) {
			return "", false, dictErr("niedozwolona nazwa w archiwum: %q", clip(raw, 80))
		}
		for _, r := range e {
			if r < 0x20 || r == 0x7f {
				return "", false, dictErr("niedozwolona ścieżka w archiwum: %q", clip(raw, 80))
			}
		}
		if e == "__MACOSX" || strings.HasPrefix(e, ".") {
			skip = true // .DS_Store, ._file, hidden directories
		}
	}
	if len(p) > dictMaxPath || len(parts) > dictMaxDepth {
		return "", false, dictErr("za długa albo za głęboka ścieżka w archiwum: %q", clip(raw, 80))
	}
	return p, skip, nil
}

// openDictArchive recognizes the format by its header and returns an entry iterator.
// Only regular files are allowed (and directories, which we skip); links and
// devices are rejected. The iterator may be called many times (we read twice).
// Each pass has its own byte budget from the decompressor (dictMaxStream) and
// aborts when ctx is cancelled (processing time limit).
func openDictArchive(ctx context.Context, p string) (archWalker, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	var zerr error
	if bytes.HasPrefix(head, []byte("PK\x03\x04")) {
		zerr = zipDirCheck(f)
	}
	f.Close()
	if zerr != nil {
		return nil, zerr
	}
	switch {
	case bytes.HasPrefix(head, []byte("PK\x03\x04")):
		return func(fn func(string, int64, io.Reader) error) error {
			zr, err := zip.OpenReader(p)
			if err != nil {
				return dictErr("nieczytelny ZIP: %v", err)
			}
			defer zr.Close()
			if len(zr.File) > dictMaxEntries {
				return dictLimitErr()
			}
			bud := &dictBudget{ctx: ctx, left: dictMaxStream}
			for _, zf := range zr.File {
				if err := bud.check(); err != nil {
					return err
				}
				if zf.FileInfo().IsDir() {
					continue
				}
				if !zf.Mode().IsRegular() {
					return dictErr("niedozwolony typ wpisu w ZIP-ie: %q", clip(zf.Name, 80))
				}
				rc, err := zf.Open()
				if err != nil {
					return dictErr("uszkodzony ZIP (%s): %v", clip(zf.Name, 80), err)
				}
				err = fn(zf.Name, int64(zf.UncompressedSize64), &budgetReader{r: rc, b: bud})
				rc.Close()
				if err != nil {
					return err
				}
			}
			return nil
		}, nil
	case bytes.HasPrefix(head, []byte{0x1f, 0x8b}), bytes.HasPrefix(head, []byte("BZh")),
		bytes.HasPrefix(head, []byte{0x28, 0xb5, 0x2f, 0xfd}), (len(head) >= 262 && string(head[257:262]) == "ustar"):
		kind := "tar"
		switch {
		case head[0] == 0x1f:
			kind = "gz"
		case head[0] == 'B':
			kind = "bz2"
		case head[0] == 0x28:
			kind = "zst"
		}
		return func(fn func(string, int64, io.Reader) error) error {
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
			var r io.Reader = f
			switch kind {
			case "gz":
				gz, err := gzip.NewReader(f)
				if err != nil {
					return dictErr("nieczytelny gzip: %v", err)
				}
				defer gz.Close()
				r = gz
			case "bz2":
				r = bzip2.NewReader(f)
			case "zst":
				// single thread and a window limit - the decoder must not eat the reader's/server's memory
				zd, err := zstd.NewReader(f, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(512<<20))
				if err != nil {
					return dictErr("nieczytelny zstd: %v", err)
				}
				defer zd.Close()
				r = zd
			}
			// The budget sits BEHIND the decompressor: it also counts data of skipped entries, which
			// tar.Reader skips over by reading them (the stream has no Seek).
			bud := &dictBudget{ctx: ctx, left: dictMaxStream}
			tr := tar.NewReader(&budgetReader{r: r, b: bud})
			entries := 0
			for {
				h, err := tr.Next()
				if err == io.EOF {
					return nil
				}
				if err != nil {
					return dictWrap(err, "uszkodzone archiwum tar: %v")
				}
				if entries++; entries > dictMaxEntries {
					return dictLimitErr()
				}
				switch h.Typeflag {
				case tar.TypeReg, tar.TypeRegA:
					if err := fn(h.Name, h.Size, tr); err != nil {
						return err
					}
				case tar.TypeDir, tar.TypeXGlobalHeader:
				default:
					return dictErr("niedozwolony typ wpisu w archiwum: %q", clip(h.Name, 80))
				}
			}
		}, nil
	}
	return nil, dictErr("nierozpoznany format archiwum — oczekuję ZIP, tar.gz, tar.bz2, tar.zst albo tar")
}

// zipDirCheck reads just the end of the file (the EOCD record, possibly ZIP64) and rejects a ZIP
// whose central directory announces more entries than dictMaxEntries or takes up
// more than dictMaxZipDir - BEFORE archive/zip loads the whole directory into memory
// (millions of empty entries are hundreds of MB of structures). We compute the region as archive/zip does:
// from the start of the directory (end - size or the recorded offset, the earlier of them)
// to the end record, because archive/zip reads entries as long as it hits their signature.
func zipDirCheck(f *os.File) error {
	const eocdLen = 22
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	size := fi.Size()
	tail := min(int64(eocdLen+65535), size)
	buf := make([]byte, tail)
	if _, err := f.ReadAt(buf, size-tail); err != nil && err != io.EOF {
		return dictErr("nieczytelny ZIP: %v", err)
	}
	// The last signature after which a record with a comment still fits (like archive/zip).
	at := -1
	for i := len(buf) - eocdLen; i >= 0; i-- {
		if string(buf[i:i+4]) == "PK\x05\x06" {
			if n := int(binary.LittleEndian.Uint16(buf[i+20:])); i+eocdLen+n <= len(buf) {
				at = i
				break
			}
		}
	}
	if at < 0 {
		return dictErr("nieczytelny ZIP: %v", "brak katalogu centralnego")
	}
	e := buf[at:]
	records := uint64(binary.LittleEndian.Uint16(e[10:]))
	dirSize := uint64(binary.LittleEndian.Uint32(e[12:]))
	dirOff := uint64(binary.LittleEndian.Uint32(e[16:]))
	end := size - tail + int64(at)
	if records == 0xffff || dirSize == 0xffffffff || dirOff == 0xffffffff {
		loc := make([]byte, 20)
		if end >= 20 {
			if _, err := f.ReadAt(loc, end-20); err == nil && string(loc[:4]) == "PK\x06\x07" {
				p := binary.LittleEndian.Uint64(loc[8:])
				rec := make([]byte, 56)
				if size >= 56 && p <= uint64(size-56) {
					if _, err := f.ReadAt(rec, int64(p)); err == nil && string(rec[:4]) == "PK\x06\x06" {
						records = binary.LittleEndian.Uint64(rec[32:])
						dirSize = binary.LittleEndian.Uint64(rec[40:])
						dirOff = binary.LittleEndian.Uint64(rec[48:])
						end = int64(p)
					}
				}
			}
		}
	}
	start := int64(0)
	if dirSize < uint64(end) {
		start = end - int64(dirSize)
	}
	if dirOff < uint64(start) {
		start = int64(dirOff)
	}
	if records > dictMaxEntries || end-start > dictMaxZipDir {
		return dictLimitErr()
	}
	return nil
}

// dictMeta - what we know about a dictionary after reading .ifo.
type dictMeta struct {
	Title    string
	Words    int64
	Unpacked int64
	Files    int
	Dropped  int
}

// ifoField reads a "key=value" field from .ifo.
func ifoField(ifo []byte, key string) string {
	for _, ln := range strings.Split(string(ifo), "\n") {
		ln = strings.TrimRight(ln, "\r")
		if k, v, ok := strings.Cut(ln, "="); ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// dictKeepExt - what stays from a dictionary archive. A whitelist, not a blacklist: KOReader
// executes <dictionary>.lua as code, and there are too many ways to write ".lua" to
// enumerate (letter case, FAT, compression). The rest (README, LICENSE, code, unknown
// formats) is skipped and counted in DictFile.Dropped.
var dictKeepExt = map[string]bool{
	".ifo": true, ".idx": true, ".dict": true, ".syn": true, ".css": true,
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true, ".webp": true, ".bmp": true,
	".ogg": true, ".oga": true, ".opus": true, ".mp3": true, ".wav": true,
	".woff": true, ".woff2": true, ".ttf": true, ".otf": true,
	".txt": true, ".md": true,
}

// dictKeepName - extensionless files with a license and description; licenses (CC BY-SA)
// require attribution, and text files are harmless (KOReader does not read them).
var dictKeepName = map[string]bool{
	"license": true, "licence": true, "copying": true, "notice": true,
	"attribution": true, "readme": true, "authors": true,
}

// dictFileKept: whether a dictionary file stays in the normalized ZIP.
func dictFileKept(p string) bool {
	low := strings.ToLower(path.Base(p))
	for _, suf := range []string{".idx.gz", ".dict.dz", ".syn.dz", ".syn.gz"} {
		if strings.HasSuffix(low, suf) {
			return true
		}
	}
	return dictKeepExt[path.Ext(low)] || dictKeepName[low]
}

// zipStoredExt - files that are already compressed; we do not pack them a second time.
var zipStoredExt = map[string]bool{".dz": true, ".gz": true, ".zip": true, ".png": true, ".jpg": true,
	".jpeg": true, ".gif": true, ".ogg": true, ".mp3": true, ".wav": true, ".woff": true, ".woff2": true, ".webp": true}

// normalizeDict reads an archive from disk, checks that it is StarDict, and writes
// a normalized ZIP to dst (root directory = name). Returns the ZIP's sha256 and metadata.
// The same content in the same entry order gives the same sha256.
// ctx limits processing time (both passes abort when it is cancelled).
func normalizeDict(ctx context.Context, src, dst, name string) (string, dictMeta, error) {
	var meta dictMeta
	if err := checkDictName(name); err != nil {
		return "", meta, &badDict{err}
	}
	walk, err := openDictArchive(ctx, src)
	if err != nil {
		return "", meta, err
	}
	// Pass 1: names, sizes, .ifo headers - we write nothing yet.
	var files []archEntry
	ifos := map[string][]byte{}
	seen := map[string]bool{}
	var total, kept int64 // total: all archive files; kept: those that stay
	count := 0
	err = walk(func(raw string, size int64, r io.Reader) error {
		p, skip, err := cleanArchivePath(raw)
		if err != nil {
			return err
		}
		if size < 0 {
			return dictErr("uszkodzone archiwum: zły rozmiar pliku %q", clip(raw, 80))
		}
		// EVERY file counts toward the limits, also skipped ones (system junk, non-dictionary
		// types): in tar its data passes through the decompressor anyway when skipping.
		if count++; count > dictMaxFiles || size > dictMaxUnpacked-total {
			return dictLimitErr()
		}
		total += size
		if skip || p == "" {
			return nil
		}
		if !dictFileKept(p) {
			meta.Dropped++
			return nil
		}
		if seen[strings.ToLower(p)] {
			return dictErr("ten sam plik dwa razy w archiwum: %q", clip(p, 80))
		}
		seen[strings.ToLower(p)] = true
		kept += size
		files = append(files, archEntry{p, size})
		if strings.HasSuffix(p, ".ifo") {
			b, err := io.ReadAll(io.LimitReader(r, 64<<10))
			if err != nil {
				return dictErr("uszkodzony plik %s: %v", clip(p, 80), err)
			}
			ifos[p] = b
		}
		return nil
	})
	if err != nil {
		return "", meta, err
	}
	if len(files) == 0 {
		return "", meta, dictErr("archiwum jest puste")
	}
	// We strip the common root directory (KOReader does the same with its own downloads).
	root := ""
	if first, _, ok := strings.Cut(files[0].name, "/"); ok {
		root = first + "/"
		for _, f := range files {
			if !strings.HasPrefix(f.name, root) {
				root = ""
				break
			}
		}
	}
	rel := func(n string) string { return strings.TrimPrefix(n, root) }
	have := map[string]bool{}
	for i := range files {
		files[i].name = rel(files[i].name)
		have[files[i].name] = true
	}
	ifoNames := make([]string, 0, len(ifos))
	for p := range ifos {
		ifoNames = append(ifoNames, rel(p))
	}
	sort.Strings(ifoNames)
	good := 0
	for _, ifo := range ifoNames {
		base := strings.TrimSuffix(ifo, ".ifo")
		if !strings.HasPrefix(strings.TrimSpace(string(ifos[root+ifo])), "StarDict's dict ifo file") {
			continue
		}
		if !(have[base+".idx"] || have[base+".idx.gz"]) || !(have[base+".dict"] || have[base+".dict.dz"]) {
			continue
		}
		good++
		if meta.Title == "" {
			meta.Title = clip(ifoField(ifos[root+ifo], "bookname"), 200)
			meta.Words, _ = strconv.ParseInt(ifoField(ifos[root+ifo], "wordcount"), 10, 64)
		}
	}
	if good == 0 {
		return "", meta, dictErr("to nie jest słownik StarDict — brakuje kompletu .ifo + .idx + .dict (albo .dict.dz) o tej samej nazwie")
	}
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	meta.Files = len(files)
	meta.Unpacked = kept
	if ctx.Err() != nil {
		return "", meta, dictErr("przetwarzanie słownika trwało za długo albo zostało przerwane")
	}
	// Pass 2: writing the ZIP (we read the archive a second time, already knowing what to accept).
	out, err := os.Create(dst)
	if err != nil {
		return "", meta, err
	}
	h := sha256.New()
	// countWriter with a limit aborts the write when the ZIP grows beyond dictMaxZip - not only after the file.
	cw := &countWriter{w: io.MultiWriter(out, h), max: dictMaxZip}
	zw := zip.NewWriter(cw)
	stamp := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	fail := func(err error) (string, dictMeta, error) {
		out.Close()
		os.Remove(dst)
		return "", meta, err
	}
	// Directories in the ZIP (deterministically), then files.
	dirs := map[string]bool{}
	for _, f := range files {
		for d := path.Dir(f.name); d != "." && d != ""; d = path.Dir(d) {
			dirs[d] = true
		}
	}
	dirList := []string{name}
	for d := range dirs {
		dirList = append(dirList, name+"/"+d)
	}
	sort.Strings(dirList)
	for _, d := range dirList {
		hd := &zip.FileHeader{Name: d + "/", Method: zip.Store, Modified: stamp}
		hd.SetMode(os.ModeDir | 0o755)
		if _, err := zw.CreateHeader(hd); err != nil {
			return fail(err)
		}
	}
	// The archive is a stream, so entries in the ZIP go in source order.
	want := map[string]int64{}
	for _, f := range files {
		want[f.name] = f.size
	}
	written := 0
	err = walk(func(raw string, size int64, r io.Reader) error {
		p, skip, err := cleanArchivePath(raw)
		if err != nil || skip || p == "" || !dictFileKept(p) {
			return err
		}
		p = rel(p)
		if _, ok := want[p]; !ok {
			return dictErr("archiwum zmieniło się w trakcie czytania")
		}
		method := zip.Deflate
		if zipStoredExt[strings.ToLower(path.Ext(p))] {
			method = zip.Store
		}
		hd := &zip.FileHeader{Name: name + "/" + p, Method: method, Modified: stamp}
		hd.SetMode(0o644)
		wr, err := zw.CreateHeader(hd)
		if err != nil {
			return err
		}
		n, err := io.Copy(wr, io.LimitReader(r, want[p]+1))
		if err != nil {
			return dictWrap(err, "uszkodzony plik %s: %v", clip(p, 80))
		}
		if n != want[p] {
			return dictErr("plik %s ma inny rozmiar niż zapowiada archiwum", clip(p, 80))
		}
		written++
		return nil
	})
	if err != nil {
		return fail(err)
	}
	if written != len(files) {
		return fail(dictErr("archiwum zmieniło się w trakcie czytania"))
	}
	if err := zw.Close(); err != nil {
		return fail(err)
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return "", meta, err
	}
	if cw.n > dictMaxZip {
		os.Remove(dst)
		return "", meta, dictZipTooBig()
	}
	return hex.EncodeToString(h.Sum(nil)), meta, nil
}

type countWriter struct {
	w   io.Writer
	n   int64
	max int64 // > 0: a write beyond this many bytes ends in an error (dictZipTooBig)
}

func (c *countWriter) Write(p []byte) (int, error) {
	if c.max > 0 && c.n+int64(len(p)) > c.max {
		return 0, dictZipTooBig()
	}
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// --- store ---

func (st *Store) dictDir() string { return filepath.Join(filepath.Dir(st.path), "dicts") }

func (st *Store) dictPath(sha string) string { return filepath.Join(st.dictDir(), sha+".zip") }

// dictTmpDir: working files (downloads, ZIP assembly) - outside the store, so that
// a failed operation does not leave junk that looks like a dictionary.
// On every use it cleans leftovers older than dictTmpMaxAge (an interrupted process,
// a restart during download) - the store has no separate startup step for dictionaries.
func (st *Store) dictTmpDir() (string, error) {
	d := filepath.Join(st.dictDir(), ".tmp")
	if err := os.MkdirAll(d, 0o700); err != nil {
		return d, err
	}
	if ents, err := os.ReadDir(d); err == nil {
		for _, e := range ents {
			if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > dictTmpMaxAge {
				os.RemoveAll(filepath.Join(d, e.Name()))
			}
		}
	}
	return d, nil
}

// AddDictFile normalizes an archive from disk (src stays untouched), writes it
// to the store and registers the version. A new version replaces older ones with the same
// name (readers take the newest, and dictionaries are large).
func (st *Store) AddDictFile(ctx context.Context, src, name, title, source, ref string) (*DictFile, error) {
	tmpDir, err := st.dictTmpDir()
	if err != nil {
		return nil, err
	}
	tmp := filepath.Join(tmpDir, "norm-"+randHex(6)+".zip")
	sha, meta, err := normalizeDict(ctx, src, tmp, name)
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp)
	fi, err := os.Stat(tmp)
	if err != nil {
		return nil, err
	}
	st.mu.Lock()
	if v := st.S.Dicts[sha]; v != nil {
		c := *v
		st.mu.Unlock()
		return &c, nil
	}
	if len(st.S.Dicts) >= dictMaxCount {
		st.mu.Unlock()
		return nil, dictErr("w magazynie jest już %d słowników — usuń niepotrzebne", dictMaxCount)
	}
	st.mu.Unlock()
	if _, err := os.Stat(st.dictPath(sha)); err != nil {
		if err := os.Rename(tmp, st.dictPath(sha)); err != nil {
			return nil, err
		}
	}
	title = clip(title, 200)
	if meta.Title != "" {
		title = meta.Title
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.S.Dicts == nil {
		st.S.Dicts = map[string]*DictFile{}
	}
	if v := st.S.Dicts[sha]; v != nil {
		c := *v
		return &c, nil
	}
	v := &DictFile{
		SHA256: sha, Name: name, Title: title, Words: meta.Words, Size: fi.Size(), Unpacked: meta.Unpacked,
		Dropped: meta.Dropped, Source: source, SourceRef: clip(ref, 200), Approved: true, Added: time.Now(),
	}
	// Older versions of the same name disappear together with their files.
	var old []string
	for k, o := range st.S.Dicts {
		if strings.EqualFold(o.Name, name) {
			old = append(old, k)
			delete(st.S.Dicts, k)
		}
	}
	st.S.Dicts[sha] = v
	err = st.saveLocked()
	for _, k := range old {
		os.Remove(st.dictPath(k))
	}
	c := *v
	return &c, err
}

// activeDictsLocked: for every name, the newest accepted version.
func (st *Store) activeDictsLocked() map[string]*DictFile {
	act := map[string]*DictFile{}
	for _, v := range st.S.Dicts {
		if !v.Approved {
			continue
		}
		k := strings.ToLower(v.Name) // as in fonts.go: FAT/macOS do not distinguish letter case
		if cur := act[k]; cur == nil || v.Added.After(cur.Added) ||
			(v.Added.Equal(cur.Added) && v.SHA256 > cur.SHA256) {
			act[k] = v
		}
	}
	return act
}

func (st *Store) ListDicts() []DictFile {
	st.mu.Lock()
	defer st.mu.Unlock()
	act := st.activeDictsLocked()
	out := []DictFile{}
	for _, v := range st.S.Dicts {
		c := *v
		c.Active = act[strings.ToLower(v.Name)] == v
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name); li != lj {
			return li < lj
		}
		return out[i].Added.Before(out[j].Added)
	})
	return out
}

func (st *Store) DeleteDict(sha string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.S.Dicts[sha] == nil {
		return errNotFound
	}
	delete(st.S.Dicts, sha)
	if err := st.saveLocked(); err != nil {
		return err
	}
	os.Remove(st.dictPath(sha))
	return nil
}

// DictTarget returns the target state of a device's dictionaries and remembers whether the
// reader reported consent. Consent comes solely from the reader's request.
func (st *Store) DictTarget(d *Device, allowed bool) []DictFile {
	st.mu.Lock()
	defer st.mu.Unlock()
	if d.DictsAllowed != allowed {
		d.DictsAllowed = allowed
		st.saveLocked()
	}
	out := []DictFile{}
	if !allowed {
		return out
	}
	for _, v := range st.activeDictsLocked() {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ReportDicts stores the inventory of dictionaries managed by koligilo.
func (st *Store) ReportDicts(d *Device, rep *DictReport) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	inv := []InstalledDict{}
	for _, f := range rep.Installed {
		if len(inv) >= dictMaxCount {
			break
		}
		if checkDictName(f.Name) != nil || !shaRe.MatchString(f.SHA256) {
			continue
		}
		inv = append(inv, InstalledDict{Name: f.Name, SHA256: f.SHA256})
	}
	sort.Slice(inv, func(i, j int) bool { return inv[i].Name < inv[j].Name })
	d.DictInventory = inv
	d.DictReportAt = &now
	return st.saveLocked()
}

// DictForDevice: the ZIP path, provided the device has consent and the version is current and accepted.
func (st *Store) DictForDevice(d *Device, sha string) (string, int) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if !d.DictsAllowed {
		return "", 403
	}
	v := st.S.Dicts[sha]
	if v == nil {
		return "", 404
	}
	if !v.Approved {
		return "", 403
	}
	return st.dictPath(sha), 200
}

// --- HTTP ---

func (s *Server) dictRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/dicts/{sha}", s.device(s.dictDownload))
	m.HandleFunc("GET /api/admin/dicts", s.admin(s.adminDicts))
	m.HandleFunc("POST /api/admin/dicts", s.admin(s.adminDictUpload))
	m.HandleFunc("DELETE /api/admin/dicts/{sha}", s.admin(s.adminDictDelete))
	s.dictCatalogRoutes(m)
}

func (s *Server) dictDownload(w http.ResponseWriter, r *http.Request, d *Device) {
	sha := r.PathValue("sha")
	if !shaRe.MatchString(sha) {
		writeJSON(w, 404, map[string]string{"error": "nie ma takiego pliku"})
		return
	}
	p, code := s.st.DictForDevice(d, sha)
	if code != 200 {
		msg := "czytnik nie pozwala synchronizować słowników"
		if code == 404 {
			msg = "nie ma takiego słownika"
		}
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	f, err := os.Open(p)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "brak pliku w magazynie"})
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("X-Koligilo-Sha256", sha)
	http.ServeContent(w, r, sha+".zip", time.Time{}, f)
}

func dictError(w http.ResponseWriter, err error) bool {
	var bd *badDict
	switch {
	case err == nil:
		return false
	case errors.As(err, &bd):
		writeJSON(w, 400, map[string]string{"error": bd.Error()})
	default:
		writeJSON(w, 500, map[string]string{"error": err.Error()})
	}
	return true
}

func (s *Server) adminDicts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"dicts": s.st.ListDicts(), "jobs": s.dictJobsSnapshot()})
}

// dictArchiveStem: the file name without archive extensions - the default directory name.
func dictArchiveStem(file string) string {
	if i := strings.LastIndexAny(file, `/\`); i >= 0 {
		file = file[i+1:]
	}
	low := strings.ToLower(file)
	for _, ext := range []string{".tar.gz", ".tar.bz2", ".tar.zst", ".tgz", ".tar", ".zip"} {
		if strings.HasSuffix(low, ext) {
			return file[:len(file)-len(ext)]
		}
	}
	return strings.TrimSuffix(file, filepath.Ext(file))
}

// adminDictUpload: multipart. One "file" field = a dictionary archive, or
// several "file" fields = loose StarDict files (.ifo/.idx/.dict.dz/.syn...). An optional
// "name" field sets the directory name on the reader.
func (s *Server) adminDictUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, dictMaxZip+dictMaxUnpacked/4+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeJSON(w, 400, map[string]string{"error": "wyślij słownik w polu „file” (multipart/form-data)"})
		return
	}
	defer r.MultipartForm.RemoveAll()
	parts := r.MultipartForm.File["file"]
	if len(parts) == 0 {
		writeJSON(w, 400, map[string]string{"error": "wyślij słownik w polu „file” (multipart/form-data)"})
		return
	}
	tmpDir, err := s.st.dictTmpDir()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	src := filepath.Join(tmpDir, "up-"+randHex(6))
	defer os.Remove(src)
	stem := ""
	if len(parts) == 1 {
		// One archive - we copy it to a working file.
		in, err := parts[0].Open()
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		defer in.Close()
		if err := copyLimited(src, in, dictMaxZip+dictMaxUnpacked/4); err != nil {
			dictError(w, err)
			return
		}
		stem = dictArchiveStem(parts[0].Filename)
	} else {
		// Loose files: we assemble a tar from them so the same path continues.
		if err := tarParts(src, parts); err != nil {
			dictError(w, err)
			return
		}
		stem = dictArchiveStem(strings.TrimSuffix(parts[0].Filename, filepath.Ext(parts[0].Filename)))
		for _, p := range parts {
			if strings.HasSuffix(strings.ToLower(p.Filename), ".ifo") {
				stem = strings.TrimSuffix(filepath.Base(p.Filename), filepath.Ext(p.Filename))
			}
		}
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		name = sanitizeDictName(stem)
	}
	// Processing has a time limit and also ends when the panel drops the connection.
	ctx, cancel := context.WithTimeout(r.Context(), dictProcessTimeout)
	defer cancel()
	v, err := s.st.AddDictFile(ctx, src, name, "", SrcUpload, "")
	if dictError(w, err) {
		return
	}
	writeJSON(w, 200, map[string]any{"dict": v})
}

func copyLimited(dst string, in io.Reader, limit int64) error {
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(in, limit+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > limit {
		return dictErr("plik większy niż %d MB", limit>>20)
	}
	return nil
}

// tarParts assembles uploaded loose files into one tar (the source for normalizeDict).
func tarParts(dst string, parts []*multipart.FileHeader) error {
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	tw := tar.NewWriter(out)
	for _, p := range parts {
		name := p.Filename
		if i := strings.LastIndexAny(name, `/\`); i >= 0 {
			name = name[i+1:]
		}
		in, err := p.Open()
		if err != nil {
			return err
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: p.Size, Typeflag: tar.TypeReg}); err != nil {
			in.Close()
			return err
		}
		_, err = io.Copy(tw, io.LimitReader(in, p.Size))
		in.Close()
		if err != nil {
			return err
		}
	}
	return tw.Close()
}

func (s *Server) adminDictDelete(w http.ResponseWriter, r *http.Request) {
	err := s.st.DeleteDict(r.PathValue("sha"))
	switch {
	case errors.Is(err, errNotFound):
		writeJSON(w, 404, map[string]string{"error": "nie ma takiego słownika"})
	case err != nil:
		writeJSON(w, 500, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, 200, map[string]bool{"ok": true})
	}
}

// dictsWire - the "dicts" field in GET /api/v1/sync.
func dictsWire(vs []DictFile) []map[string]any {
	out := []map[string]any{}
	for _, v := range vs {
		out = append(out, map[string]any{
			"name": v.Name, "sha256": v.SHA256, "size": v.Size, "unpacked": v.Unpacked,
			"url": "/api/v1/dicts/" + v.SHA256,
		})
	}
	return out
}
