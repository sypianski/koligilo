-- Katalog angielski wtyczki (TASK-67.3): polski napis z `_("…")` → angielski.
-- Klucz musi być DOKŁADNIE literałem z main.lua / _meta.lua (pilnuje tego
-- tests/i18n_test.lua); brak wpisu = zwracany jest polski oryginał.
-- Nazewnictwo wg docs/glosariusz-en.md. Tu tylko próbka dowodząca działania
-- mechanizmu — resztę napisów tłumaczy osobne zadanie.
return {
    ["Synchronizuj teraz"] = "Sync now",
    ["Synchronizuj"] = "Sync",
    ["Później"] = "Later",
    ["Nie teraz"] = "Not now",
    ["Anuluj"] = "Cancel",
    ["Połącz"] = "Connect",
    ["Odłącz"] = "Disconnect",
    ["Połącz z komputerem…"] = "Connect to computer…",
    ["Odłącz to urządzenie"] = "Disconnect this reader",
    ["Zgody (co wolno koligilo na tym czytniku)"] = "Permissions (what koligilo may do on this reader)",
    ["Niepołączone z żadnym serwerem"] = "Not connected to any server",
    ["Połączono: %1"] = "Connected: %1",
    ["Synchronizuj czcionki"] = "Sync fonts",
    ["Synchronizuj słowniki"] = "Sync dictionaries",
    ["Wyślij wtyczkę na serwer…"] = "Send plugin to server…",
    ["Wtyczki to programy z pełnym dostępem do czytnika."] = "Plugins are programs with full access to the reader.",
}
