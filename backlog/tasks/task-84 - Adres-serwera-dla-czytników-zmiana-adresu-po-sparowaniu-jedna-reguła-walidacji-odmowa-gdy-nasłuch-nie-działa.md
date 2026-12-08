---
id: TASK-84
title: >-
  Adres serwera dla czytników: zmiana adresu po sparowaniu, jedna reguła
  walidacji, odmowa gdy nasłuch nie działa
status: To Do
assignee: []
created_date: '2026-12-08 16:30'
labels:
  - audyt
dependencies: []
ordinal: 94000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Z audytu TASK-81. Wszystko dotyczy tego, jaki adres serwera dostaje czytnik i co się dzieje, gdy adres jest zły albo się zmienił.

1. **Sparowany czytnik nie ma jak zmienić adresu serwera.** Tryb komputera, czytnik sparowany pod `http://192.168.1.23:7210`; router daje komputerowi inny adres → cicha synchronizacja tylko loguje błąd, a jedyne wyjście to „Odłącz” i parowanie od nowa (nowe urządzenie, skasowana baza). Gorszy wariant: pod starym adresem stoi inny koligilo → 401 z JSON-em `error` → czytnik kasuje token. Propozycja: pozycja menu „Zmień adres serwera…” (reguły `Sync.pairServerURL`, potwierdzenie, token i baza zostają) oraz ponowne wykrycie w sieci lokalnej po nieudanej ręcznej synchronizacji.
2. **Aplikacja przyjmuje „Adres dla czytników”, którego wtyczka nie akceptuje** (`checkMoveURL` w `transfer.go`, `desktop.go` kontra `Sync.movedURL`): goła nazwa hosta z `http://`, IPv6 w nawiasach, `http://` na hoście publicznym, nazwa z podkreślnikiem. Wykrywanie w sieci jest po cichu odrzucane, a po wpisaniu kodu serwer zakłada urządzenie i czytnik odpowiada „adres, którego nie mogę przyjąć” (sierota). Propozycja: ta sama reguła po stronie Go przy zapisie adresu i przed `Provision` w `adminRVClaim`, z błędem w panelu.
3. **Parowanie nie sprawdza, czy nasłuch czytników działa.** Gdy port 7210 jest zajęty (`devErr`), `publicURL()` dalej zwraca `http://ip:7210`; kabel, kod i wykrywanie dają czytnikowi adres, pod którym słucha ktoś inny. Propozycja: `usbTarget`, `adminRVClaim` (tryb komputera) i `discoveryAnswer` odmawiają przy niedziałającym nasłuchu, z treścią `devErr`.
4. **Kabel w trybie „Mój serwer”** zapisuje na czytniku adres, którym PANEL łączy się z serwerem (`c.Server`), a nie `public_url` serwera (kod i przenosiny używają `public_url`). Panel podłączony przez Tailscale, tunel albo localhost da czytnikowi adres, pod który ten nie dotrze. Propozycja: pobrać `public_url` z `/api/admin/state` (jak `moveOut`), `c.Server` tylko zapasowo.
5. **`koligilo serve` bez `--rendezvous`** szuka kodu u siebie, a wtyczka otwiera sesję w `koligilo.sypian.ski`: parowanie kodem na własnym serwerze zawsze kończy się „nie ma czytnika z takim kodem”, choć panel pisze „kod idzie przez serwer autora koligilo”. Do decyzji: domyślny punkt kontaktowy `serve` = `DefaultRendezvous` (jak w aplikacji na komputerze) czy tekst panelu brany z faktycznej konfiguracji.
6. **Ręczny adres bez protokołu** spada na `http://` przy każdej porażce `https://` (`askServerAddress`), także dla hosta publicznego — token i synchronizacja idą wtedy otwartym tekstem. Propozycja: spadek na http tylko dla hosta prywatnego.
7. Drobne: w aplikacji na komputerze brak adresu przy przejęciu kodu daje komunikat „uruchom go z --public-url” zamiast odesłania do „Adres dla czytników”; wykrycie panelu w sieci przy niedostępnym porcie kończy się „Nie udało się rozpocząć parowania” bez podpowiedzi o zaporze i bez przejścia na kod.
<!-- SECTION:DESCRIPTION:END -->
