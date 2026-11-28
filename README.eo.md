<div align="center">
  <img src="docs/icon.png" width="96" height="96" alt="" />
  <h1>koligilo</h1>
  <p>Agordu KOReader per panelo en via komputilo, kaj la samaj agordoj atingos ĉiujn viajn legilojn.</p>
  <p>de <a href="https://sypian.ski/">Jakub Sypiański</a></p>
  <p><strong>Beta.</strong> Rimarkoj estas tre bonvenaj: <a href="https://github.com/sypianski/koligilo/issues">raportu ĉe GitHub</a> aŭ skribu al jakub.sypianski@gmail.com.</p>

  [![Permesilo: AGPL v3](https://img.shields.io/badge/License-AGPL%20v3-blue.svg)](LICENSE)
  ![Platformo](https://img.shields.io/badge/computer-macOS%20%C2%B7%20Windows%20%C2%B7%20Linux-brightgreen)
  ![Legilo](https://img.shields.io/badge/reader-KOReader-lightgrey)
  ![Interfaco](https://img.shields.io/badge/interface-English%20%C2%B7%20Polski-orange)

  <p><a href="https://sypian.ski/koligilo/">Retejo</a></p>

  <p><a href="README.md">English</a> · <a href="README.pl.md">Polski</a> · <b>Esperanto</b></p>
</div>

<p align="center">
  <img src="docs/demo.png" width="800" alt="Ekrankopio de la panelo de koligilo kun ekzemplaj datumoj: peto pri parigo kun kvarcifera kodo kaj tri konektitaj legiloj" />
</p>

Tiparon, marĝenojn, statusbreton aŭ stilajn plibonigojn vi agordas per panelo en via komputilo, kun la samaj nomoj, priskriboj kaj antaŭagordoj kiel en KOReader, anstataŭ trairi la menuojn de ĉiu legilo aparte. Ŝanĝoj faritaj en unu legilo ankaŭ atingas la aliajn, kaj kontojn de Wallabag, kosync aŭ Dropbox vi entajpas nur unufoje. Ĉio restas ĉe vi: la servilo estas via propra komputilo, ne nubo.

La panelo kaj la kromprogramo por la legilo ekzistas en la angla kaj la pola. La panelo elektas la lingvon laŭ via retumilo (ŝanĝu ĝin malsupre dekstre), kaj la kromprogramo uzas la polan, kiam KOReader estas agordita pole, alie la anglan.

## Elŝuto

La parto por la komputilo funkcias en **macOS, Windows kaj Linux**. Ĉie ĝi estas la sama aplikaĵo kun la sama panelo.

| Sistemo | Dosiero | Rimarkoj |
|---|---|---|
| macOS (Apple Silicon kaj Intel) | [koligilo.dmg](https://github.com/sypianski/koligilo/releases/latest/download/koligilo.dmg) | Malfermu ĝin kaj trenu koligilo en Aplikaĵojn. Subskribita kaj notariigita de Apple. Post fermo de la fenestro ĝi restas en la menubreto, do la legiloj plu sinkroniĝas. |
| Windows | [koligilo-windows-amd64.exe](https://github.com/sypianski/koligilo/releases/latest/download/koligilo-windows-amd64.exe) | La panelo malfermiĝas en via retumilo. Ĉe la unua lanĉo permesu aliron en **privataj retoj** en la fajroŝirmilo de Windows, alie la legiloj ne trovos la komputilon. SmartScreen: „More info” → „Run anyway”. |
| Linux | [amd64](https://github.com/sypianski/koligilo/releases/latest/download/koligilo-linux-amd64) · [arm64](https://github.com/sypianski/koligilo/releases/latest/download/koligilo-linux-arm64) | `chmod +x` kaj lanĉu ĝin; la panelo malfermiĝas en via retumilo. Se vi uzas fajroŝirmilon, malfermu TCP 7210 kaj UDP 47470. |
| Legilo | [koligilo.koplugin.zip](https://github.com/sypianski/koligilo/releases/latest/download/koligilo.koplugin.zip) | Malpaku en `koreader/plugins/` kaj relanĉu KOReader, aŭ konektu la legilon per kablo, kaj la panelo mem instalos ĝin. |

En Windows kaj Linux ankoraŭ ne estas piktogramo en la taskopleto: la panelo funkcias, dum la procezo funkcias, do fermo de ĝia fenestro haltigas la sinkronigon.

Ĝis nun ĝi estis testita ĉefe en macOS kaj en legiloj kun Android. Raportoj el Windows, Linux, Kobo, Kindle kaj PocketBook estas aparte bonvenaj.

## Agordu unufoje, en la panelo

La langeto „Ustawienia czytników” (agordoj de legiloj) montras 30 opciojn de KOReader en sep fakoj (tiparo, paĝa aranĝo, dokumentaj agordoj, stilaj plibonigoj, statusbreto, dosierfoliumilo, legaj statistikoj), kun la propraj nomoj, priskriboj, antaŭagordoj kaj intervaloj de KOReader. Ŝanĝo farita tie atingas ĉiun legilon ĉe ĝia sekva sinkronigo. Ĉion, kion la mapo ne konas, vi ankoraŭ povas redakti kiel krudajn valorojn sub „Zaawansowane” (altnivelaj).

Kontojn vi entajpas unufoje en la panelo: kosync, Wallabag, Dropbox (ensaluto per kodo), WebDAV kaj FTP por sinkronigo de statistikoj kaj vortaro. Nova legilo ricevas ilin ĉe sia unua sinkronigo.

## Elektu, kio iras kien

Vi elektas grupojn de agordoj por ĉiu aparato: aspekto de teksto, tipara grando kaj marĝenoj, stilaj korektoj, tiparoj, piedlinio kaj progresbreto, vortaroj, gestoj, klavkombinoj, profiloj, dosiermastrumilo, opcioj de statistikoj, kontoj, KOPad, ekrana klavaro, AI-asistanto, Rosetta. Via Kindle povas kunhavi vortarojn kaj gestojn, sed konservi sian propran tiparan grandon.

La grupo KOPad sinkronigas nur unu aferon: la mapadon de butonoj de ludregilo — kiun rolon plenumas ĉiu butono de ĉiu konata aranĝo (Xbox, PlayStation, Nintendo, Valve) kaj kion ĉiu rolo faras dum legado (ekz. RB malfermas la supran menuon anstataŭ ŝanĝi paĝon) — kiun vi redaktas en la panelo: Ustawienia czytników → KOPad. Ĉu KOPad estas ŝaltita kaj kiun aranĝon havas la ludregilo, restas en ĉiu aparato.

Agordoj kunfandiĝas ŝlosilon post ŝlosilo. Agordoj, kiuj apartenas al unu aparato (ekrana DPI, fronta lumo, vojoj, Wi-Fi, turnado, nokta reĝimo), neniam estas sinkronigataj. Se pli ol duono de la sinkronigataj agordoj malaperas samtempe, ekzemple pro difektita dosiero, la legilo haltas kaj sendas nenion.

## Parigo de legilo

En la legilo: **Menu → Tools → koligilo → Połącz z komputerem**.

- **Sama Wi-Fi-reto:** la legilo mem trovas la komputilon; vi komparas kvarciferan kodon kaj konfirmas en la panelo.
- **Kablo:** la panelo instalas la kromprogramon kaj parigas la legilon.
- **Ajna alia reto** (universitata, hotela, VPN): la legilo montras okliteran kodon (literoj kaj ciferoj), kiun vi entajpas en la panelon.

Post la parigo la legilo sinkroniĝas ĉiufoje, kiam ĝi konektiĝas al Wi-Fi, aŭ kiam vi frapetas „Synchronizuj teraz”. La komputilo devas esti ŝaltita kaj atingebla (sama reto aŭ Tailscale); ĝis tiam la ŝanĝoj atendas en la legilo.

### Kio trapasas la servilon de la aŭtoro

Nur parigo per kodo el alia reto uzas la renkontejon `koligilo.sypian.ski`, servilon de la aŭtoro. Dum maksimume 10 minutoj, nur en la memoro, ĝi tenas la modelon de la legilo, la adreson de via servilo kaj la ŝlosilon por tiu legilo; ĝi forigas ilin, tuj kiam la legilo ricevas ilin. Viajn agordojn, kontojn aŭ librojn ĝi neniam vidas. Parigo en la sama Wi-Fi-reto aŭ per kablo ne uzas ĝin. Vi povas funkciigi vian propran: `koligilo --rendezvous ADRESO` en la komputilo kaj la ŝlosilo `rendezvous` en `settings/koligilo.lua` en la legilo.

### Kun kio alia la komputilo konektiĝas

Nur kiam vi uzas funkcion, kiu bezonas tion: la galerio kaj ĝisdatigoj de kromprogramoj kaj la katalogo de tiparoj (`api.github.com`, `codeload.github.com`, `raw.githubusercontent.com`), aldono de vortaro (la retejoj el la katalogo de vortaroj), ensaluto al Dropbox (`api.dropboxapi.com`) kaj la butono "Sprawdź połączenie" (Check connection) en la langeto "Konta" (Accounts) (la adresoj de viaj kontoj).

### Kiu fidas kiun

- **La administra ĵetono de la panelo estas la ŝlosilo al ĉio.** Kiu havas ĝin, tiu ŝanĝas la agordojn de ĉiuj parigitaj legiloj, ankaŭ la adresojn de la kontoj kosync kaj Wallabag. En la komputilo la panelo aŭskultas nur ĉe 127.0.0.1; en VPS tenu ĝin malantaŭ HTTPS.
- **La legilo kaj la komputilo interparolas per simpla HTTP** (pordo 7210) en la loka reto aŭ per Tailscale. En nefidinda reto subaŭskultanto vidas la ĵetonon de la legilo kaj la pasvortojn de la kontoj, kiuj iras al ĝi. Servilon en VPS metu malantaŭ HTTPS.
- **La pasvortoj de la kontoj ne estas ĉifritaj**: ili estas en `state.json` (legebla nur de via uzanto) kaj en la agordoj de KOReader en la legiloj, same kiel KOReader mem tenas ilin.
- **Kodo atingas la legilon nur kun ĝia konsento.** Instalon de kromprogramoj kaj ĝisdatigon de koligilo oni ŝaltas en la menuo de la legilo kaj konfirmas en la legilo ĉiufoje; nek la panelo nek la servilo povas fari tion memstare. Elŝutoj estas kontrolataj per sumo sha256, la valoroj de agordoj estas Lua-literaloj, kiujn la kromprogramo neniam plenumas, kaj agordojn de la aparato (Wi-Fi, SSH, OTA-ĝisdatigoj, prokurilo, vojoj) koligilo ne sinkronigas, kion ajn la servilo sendas.

Sekurecan problemon bonvolu raporti retpoŝte, ne en publika raporto.

## Krome

- **Via propra servilo.** Anstataŭ la komputilo, VPS povas esti la servilo (`koligilo serve`). La datumoj transiras inter ili sen nova parigo de la legiloj. Detaloj: [docs/ARCHITEKTURA.md](docs/ARCHITEKTURA.md) (pole).
- **Kromprogramoj.** Galerio de kromprogramoj por KOReader el GitHub, fiksitaj al konkreta enmeto (commit). Instalo, ĝisdatigo aŭ forigo okazas nur post via konfirmo en la legilo (KOReader 2025.08 aŭ pli nova).
- **Ĝisdatigo de koligilo.** La legilo mem povas proponi pli novan version de koligilo, sed nur se vi ŝaltas tion en la menuo de la legilo ("Pozwól aktualizować koligilo"). Vi konfirmas ĉiun ĝisdatigon en dialogo kun ambaŭ versionumeroj, la dosiero estas kontrolita per sumo sha256, kaj poste KOReader devas relanĉiĝi. La antaŭa versio restas en `.koligilo-old-koligilo` ĝis la sekva starto.
- **Kion koligilo ne faras.** Ĝi ne movas librojn nek legoprogreson. Kiel vi sinkronigas ilin, dependas de vi (ekzemple per la enkonstruita progres-sinkronigo de KOReader aŭ per Syncthing); koligilo zorgas nur pri agordoj.

## Kiel tio estis farita

koligilo estis skribita grandparte de Claude, laŭ miaj specifoj kaj sub mia gvidado („vibe coding”). Mi kontrolis kaj testis la rezultojn. Antaŭ la publika eldono la kodo trairis ankaŭ kvar kontrolpasojn (servilo, elŝutoj kaj arkivoj, kromprogramo por la legilo, panelo kaj deponejo), kaj mi riparis la gravajn kaj mezgravajn trovaĵojn, i.a. truon de falsitaj petoj en „Sprawdź połączenie”, bombojn en vortaraj arkivoj kaj malfortan protekton kontraŭ diveno de paraj kodoj. Tio ne estas sendependa revizio. Traktu koligilo kiel ĉiun junan projekton kaj raportu, kion vi trovos.

## Rimarkoj

koligilo estas en beta-stadio. Se io rompiĝas, kondutas strange aŭ mankas, sciigu min:

- [Raportu ĉe GitHub](https://github.com/sypianski/koligilo/issues/new). Cimoj, ideoj kaj demandoj ĉiuj taŭgas tie; indiku la modelon de via legilo, la version de KOReader kaj la sistemon de via komputilo.
- Aŭ skribu al jakub.sypianski@gmail.com.

Antaŭ la unua sinkronigo faru sekurkopion de `settings.reader.lua` kaj de la dosierujo `settings/` el via dosierujo de KOReader.

## Kompilado el fontkodo

Necesas Go 1.24 aŭ pli nova.

```bash
make test       # testoj de Go, logiko de la kromprogramo en Lua, sintakso de la interfaco
make dist       # programoj por macOS, Linux kaj Windows + zip de la kromprogramo
make mac-app    # koligilo.app kaj .dmg (en Mac)
```

## Subteno

koligilo estas senpaga. Se ĝi utilas al vi, vi povas [regali min per kafo ĉe Ko-fi](https://ko-fi.com/sypianski).

## Dankoj

[KOReader](https://github.com/koreader/koreader) (AGPL-3.0): la nomoj, priskriboj kaj antaŭagordoj de la opcioj en la panelo estas generitaj el ĝia fontkodo kaj tradukoj. La panelo uzas la tiparon [Atkinson Hyperlegible Next](https://github.com/googlefonts/atkinson-hyperlegible-next) (SIL OFL 1.1). La sola ekstera Go-modulo estas [klauspost/compress](https://github.com/klauspost/compress) (BSD-3-Clause kaj aliaj, por zstd-vortaroj); kompletaj permesiltekstoj: [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES). koligilo estas sub la permesilo GNU Affero General Public License v3.0, vidu [LICENSE](LICENSE).

---

<p align="center">koligilo · <a href="https://sypian.ski/">Jakub Sypiański</a> · AGPL-3.0</p>
