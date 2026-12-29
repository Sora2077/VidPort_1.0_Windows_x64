# VidPort 1.0.0

В папке находятся исходники расширения и программы для Windows x64.
Обычная установка описана в START.txt. Сборка нужна только разработчикам.

## Сборка из PowerShell

Понадобится Go 1.24 или новее. Для тестов JavaScript используется Node.js 22 или новее.
Сборка релиза выполнена с помощью Go 1.27.5. В каталоге source выполните команды ниже.

```powershell
go mod verify
go test ./...
node --test video.test.mjs
$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"
go build -buildvcs=false -trimpath -ldflags="-s -w" -o VidPort.exe .
```

Go встраивает файлы extension и id.txt в исполняемый файл. Файл
resource_windows_amd64.syso содержит значок и манифест Windows. Чтобы
пересоздать его после изменения значка, выполните перед сборкой следующую команду.

```powershell
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico vidport.ico -manifest vidport.manifest -o resource_windows_amd64.syso
```

## Компоненты

- extension/video.mjs проверяет адрес текущей вкладки и извлекает идентификатор видео.
- extension/worker.mjs управляет одной загрузкой, значком и горячими клавишами. Состояние хранится в chrome.storage.session.
- main.go обрабатывает сообщения Native Messaging. Разрешён только origin с ID из id.txt. Сверка публичного ключа расширения с ID входит в тесты.
- save.go формирует адрес из проверенного ID, запускает yt-dlp без оболочки, проверяет дорожки через ffprobe и сохраняет файл с уникальным именем.
- install.go и tools.go устанавливают и проверяют компоненты. platform_windows.go регистрирует хост в HKCU для Chrome и Edge. Фоновая служба и сетевой порт не нужны.
- platform_linux.go служит для тестирования переносимой части. Установщик рассчитан на Windows.

## Проверка

Обычные тесты выполняются локально. Они проверяют разбор ссылок, манифесты, команды,
протокол сообщений, обработку прогресса и сохранение одноимённых файлов.
Для проверки архивов из START.txt задайте VIDPORT_TEST_PACKAGES равным пути к папке
с тремя файлами. Тест загрузки из GitHub выполняется только при VIDPORT_TEST_NETWORK=1.
Для него потребуется около 187 МБ трафика. Запустить оба вида проверок можно командой
`go test -count=1 -timeout 8m ./...`.

## Сторонние проекты

Встроенные Go и golang.org/x/sys распространяются на условиях, указанных в LICENSE-Go.txt
и LICENSE-x-sys.txt. Установщик отдельно получает утилиты из проектов
[yt-dlp](https://github.com/yt-dlp/yt-dlp), [Deno](https://github.com/denoland/deno)
и [FFmpeg](https://ffmpeg.org/) в [сборке Gyan](https://www.gyan.dev/ffmpeg/builds/).
Условия использования и исходные коды доступны на страницах соответствующих проектов.
