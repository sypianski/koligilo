#!/usr/bin/env python3
"""Refreshes fontcatalog_data.go: the catalog of recommended reading fonts (TASK-37).

  python3 scripts/font-catalog.py        (needs `gh` and network)

For every family it takes the HEAD of the author's repository branch, PINS the URLs to
a specific commit (raw.githubusercontent.com/<repo>/<commit>/<path>),
downloads the files, computes sha256 and checks the sfnt header. The koligilo server then downloads
only these URLs and rejects a file with a different sum. Licenses are checked
by hand before a family is added to the FAM list (all here are SIL OFL 1.1).
"""
import json, subprocess, hashlib, urllib.request, urllib.parse, sys, os
os.chdir(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
S4=["Regular","Italic","Bold","BoldItalic"]
def f(pat, names=None): return [pat.format(s) for s in S4]
FAM=[
 dict(id="literata",tags="lat cyr grc",commit="0c2761b727a1b3a7cffd313c37f0f5163dfc7a63",name="Literata",repo="googlefonts/literata",branch="main",desc="Krój zaprojektowany do długiego czytania na ekranie (dla Google Play Books). Łacina, cyrylica, greka.",scripts="łacina, cyrylica, greka",files=f("fonts/ttf/Literata-{}.ttf")),
 dict(id="source-serif",tags="lat cyr grc",commit="80d3f8894c09c937bebfa9011247d2e1c79fd6f4",name="Source Serif 4",repo="adobe-fonts/source-serif",branch="release",desc="Neutralna, czytelna antykwa Adobe. Dobra do tekstów naukowych.",scripts="łacina, cyrylica, greka",files=["OTF/SourceSerif4-Regular.otf","OTF/SourceSerif4-It.otf","OTF/SourceSerif4-Bold.otf","OTF/SourceSerif4-BoldIt.otf"]),
 dict(id="eb-garamond",tags="lat grc",commit="106a4a6d377987459ae5e68673a4570f13b957fb",name="EB Garamond",repo="octaviopardo/EBGaramond12",branch="master",desc="Klasyczna garamondowa antykwa, elegancka w druku i na dużych ekranach. Pełna łacina, greka.",scripts="łacina, greka",files=f("fonts/otf/EBGaramond-{}.otf")),
 dict(id="merriweather",tags="lat cyr",commit="4481226b336843648b5b2ee64f75737f262ded15",name="Merriweather",repo="SorkinType/Merriweather",branch="master",desc="Mocna, szeroka antykwa o dużym x-height, czytelna na małych ekranach i e-ink.",scripts="łacina, cyrylica",files=f("fonts/ttf/Merriweather-{}.ttf")),
 dict(id="lora",tags="lat cyr",commit="2d53b449b60e185b39f671b44fded83e0910ad30",name="Lora",repo="cyrealtype/Lora-Cyrillic",branch="main",desc="Nowoczesna antykwa o kaligraficznym rysunku, dobra do beletrystyki.",scripts="łacina, cyrylica",files=f("fonts/ttf/Lora-{}.ttf")),
 dict(id="noto-serif",tags="lat cyr grc",lic="OFL-1.1",commit="42af67ccd12bc0e31ed85384bf73e39248265374",name="Noto Serif",repo="notofonts/notofonts.github.io",branch="main",desc="Uniwersalna antykwa Google, pewny wybór przy mieszanych alfabetach.",scripts="łacina, cyrylica, greka",files=f("fonts/NotoSerif/hinted/ttf/NotoSerif-{}.ttf")),
 dict(id="charis-sil",tags="lat cyr ipa",commit="5ec7633b01adb2dec51a7c258c5e7e1fc1b82120",name="Charis",repo="silnrsi/font-charis",branch="master",desc="Antykwa SIL oparta na Bitstream Charter, z ogromnym zestawem znaków diakrytycznych i IPA. Dla filologii.",scripts="łacina (rozszerzona), cyrylica, IPA",files=f("references/v7000/Charis-{}.ttf")),
 dict(id="gentium-book-plus",tags="lat grc cyr ipa",commit="c863a83aa401bdf1ecc87a222c3226e88b5d7a44",name="Gentium Book",repo="silnrsi/font-gentium",branch="master",desc="Antykwa SIL z pełną greką polytoniczną i szerokimi znakami diakrytycznymi. Dla klasyków.",scripts="łacina, greka (polytoniczna), cyrylica",files=f("references/v7000/GentiumBook-{}.ttf")),
 dict(id="amiri",tags="ara lat",commit="d3d0c5cb6fe7196cb4a58608fc5c8ecd2e6e80fa",name="Amiri",repo="aliftype/amiri",branch="main",desc="Naskh w stylu klasycznych druków bulackich. Do tekstów arabskich (z łaciną).",scripts="arabski, łacina",files=f("fonts/Amiri-{}.ttf")),
 dict(id="atkinson-hyperlegible",tags="lat acc",commit="1cb311624b2ddf88e9e37873999d165a8cd28b46",name="Atkinson Hyperlegible",repo="googlefonts/atkinson-hyperlegible",branch="main",desc="Krój Braille Institute o maksymalnej rozróżnialności liter. Dla osób słabowidzących.",scripts="łacina",files=f("fonts/ttf/AtkinsonHyperlegible-{}.ttf")),
 dict(id="opendyslexic",tags="lat acc",commit="1824da5c0e41dc3e13ffc7f3a636dcaf695d61b7",name="OpenDyslexic",repo="antijingoist/opendyslexic",branch="main",desc="Krój z obciążonymi dołami liter, ułatwiający czytanie osobom z dysleksją.",scripts="łacina",files=["compiled/OpenDyslexic-Regular.otf","compiled/OpenDyslexic-Italic.otf","compiled/OpenDyslexic-Bold.otf","compiled/OpenDyslexic-BoldItalic.otf"]),
 dict(id="crimson-pro",tags="lat",commit="475ca6a0469ba2bd9c2a3bbf038957099392c04d",name="Crimson Pro",repo="Fonthausen/CrimsonPro",branch="master",desc="Garamondowa antykwa z rodziny Crimson, lekka i zwarta, dobra do tekstów naukowych.",scripts="łacina",files=f("fonts/otf/CrimsonPro-{}.otf")),
 dict(id="vollkorn",tags="lat cyr grc",commit="38ab7a896bd6b163ac7f834ec696d6c68e5dedd6",name="Vollkorn",repo="FAlthausen/Vollkorn-Typeface",branch="master",desc="Ciemna, ciepła antykwa o mocnym kolorze strony. Dobrze wygląda na e-papierze.",scripts="łacina, cyrylica, greka",files=f("fonts/ttf/Vollkorn-{}.ttf")),
 dict(id="pt-serif",tags="lat cyr",commit="e7db6ca603fd4862010383ff17ffd6cc4ffac1c0",name="PT Serif",lic="OFL-1.1",repo="google/fonts",branch="main",desc="Pragmatyczna antykwa ParaType o dużej rozróżnialności, dobra przy polsko-rosyjskich tekstach.",scripts="łacina, cyrylica",files=f("ofl/ptserif/PT_Serif-Web-{}.ttf")),
]
def gh(path, jq): return subprocess.check_output(["gh","api",path,"--jq",jq],text=True).strip()
STARTER={"literata","vollkorn","atkinson-hyperlegible","opendyslexic"}
out=[]
for fam in FAM:
    try: br=gh(f"repos/{fam['repo']}","(.default_branch)")
    except Exception: br=fam["branch"]
    sha=fam.get("commit") or gh(f"repos/{fam['repo']}/commits/{br}",".sha")  # commit from FAM = pinned earlier, leave it alone
    fam["branch"]=br; fam["commit"]=sha
    lic=gh(f"repos/{fam['repo']}",'.license.spdx_id // "?"'); fam["license"]=fam.get("lic") or lic  # lic= OFL checked by hand, when the repo license does not describe the fonts (Noto, google/fonts)
    assert fam["license"]=="OFL-1.1", (fam["id"],lic)
    fam["starter"]=fam["id"] in STARTER
    items=[]
    for p in fam["files"]:
        url=f"https://raw.githubusercontent.com/{fam['repo']}/{sha}/{urllib.parse.quote(p)}"
        try: b=urllib.request.urlopen(url,timeout=60).read()
        except Exception as e: print("FAIL",fam["id"],p,e); continue
        m=b[:4]
        ok = m in (b"\x00\x01\x00\x00",b"OTTO",b"true")
        name=p.rsplit("/",1)[1]
        items.append(dict(file=name,path=p,url=url,sha256=hashlib.sha256(b).hexdigest(),size=len(b),magic_ok=ok))
        print(fam["id"],name,len(b),ok,flush=True)
    fam["items"]=items; del fam["files"]
    assert all(i["magic_ok"] for i in items) and len(items)==4, fam["id"]
    out.append(fam)


def q(s): return json.dumps(s,ensure_ascii=False)
L=["// Code generated by scripts/font-catalog.py -- do not edit by hand.","","package main","","var fontCatalog = []FontFamily{"]
for f in out:
    L.append("\t{")
    L.append(f"\t\tID: {q(f['id'])}, Name: {q(f['name'])}, Scripts: {q(f['scripts'])}, License: {q(f['license'])},")
    L.append(f"\t\tSource: {q('https://github.com/'+f['repo']+'/tree/'+f['commit'])}, Starter: {str(f['starter']).lower()}, Tags: []string{{{', '.join(q(t) for t in f['tags'].split())}}},")
    L.append(f"\t\tDescription: {q(f['desc'])},")
    L.append("\t\tFonts: []CatalogFont{")
    for i in f["items"]:
        L.append(f"\t\t\t{{{q(i['file'])}, {q(i['url'])}, {q(i['sha256'])}, {i['size']}}},")
    L.append("\t\t},")
    L.append("\t},")
L.append("}")
open("fontcatalog_data.go","w").write("\n".join(L)+"\n")
print(len(out),"rodzin")
