# Zalman Alpha 2 DS — Linux Driver

[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![Platform](https://img.shields.io/badge/Linux-333?logo=linux&logoColor=white)]()
[![USB](https://img.shields.io/badge/USB-0483%3A5740-blue)]()
[![Interface](https://img.shields.io/badge/Interface-CDC%20ACM%20%2F%20libusb-blueviolet)]()
[![License](https://img.shields.io/badge/License-WTFPL-orange)](LICENSE)

> [English version](README.en.md)

Драйвер для встроенного USB-дисплея **Zalman Alpha 2 DS** (OEM-контроллер
HWCX-TECH): цветной экран 320×320 на помпе СЖО. Поддерживает загрузку фоновых
картинок (JPEG), тем `.th`, RLE-оверлей для системной информации, яркость и
поворот.

<p align="center">
  <img src="docs/images/zalman-waterblock.png" alt="Zalman Alpha 2 DS"><br>
  <em>Помпа СЖО Zalman Alpha 2 DS со встроенным дисплеем.</em>
</p>

<p align="center">
  <img src="docs/images/display-status.png" alt="Кадр статуса на дисплее"><br>
  <em>Пример RLE-оверлея: строки с полосами (HeatColor) и имена CPU/GPU.</em>
</p>

## Возможности

- **Handshake** — полная инициализация USB (CDC-init → VRFY → токен → ACK)
- **Фон** — статичная JPEG-картинка, live-стрим, заливка темы `.th` во флеш
- **Оверлей** — RLE-кадры поверх фона (полные/инкрементальные, BGRA)
- **Яркость и поворот** — команды `08`, поворот персистентный
- **Keep-alive** — подсветка не гаснет (порт молчит ~1 с — экран пухнет)
- **Hot-plug** — ожидание подключения устройства, автоматический reconnect при
  отключении USB (backoff 1 s → 30 s)
- **Graceful shutdown** — корректное завершение по SIGINT/SIGTERM
- **Авто-восстановление** — USB port reset + повторный handshake при залипании
- **systemd сервис** — автозапуск при загрузке

## Устройство

| Параметр | Значение |
|----------|----------|
| Тип | полноцветный IPS, 320×320, пиксель BGRA (32 бита) |
| Интерфейс | USB 2.0 Full-Speed, класс CDC ACM (Virtual COM Port) |
| VID:PID | `0483:5740` (STMicroelectronics) |
| Эндпоинты | bulk OUT `0x02`, bulk IN `0x82`, INT IN `0x81` |
| Слои | JPEG-фон + RLE-оверлей (композитинг по альфе) |

Документация протокола:
- [ZALMAN_ALPHA2_DS_PROTOCOL_RU.md](docs/ZALMAN_ALPHA2_DS_PROTOCOL_RU.md)
- [ZALMAN_ALPHA2_DS_PROTOCOL_EN.md](docs/ZALMAN_ALPHA2_DS_PROTOCOL_EN.md)

## Требования

| Компонент | Требование |
|-----------|-----------|
| **Go** | >= 1.26 (по go.mod) |
| **ОС** | Linux (libusb, udev) |
| **Сборка** | `gcc`, `pkg-config`, `libusb-1.0-0-dev` (cgo/gousb) |
| **Рантайм** | `libusb-1.0-0` (динамическая линковка, обязательно) |
| **Дисплей** | подключён по USB, виден как `0483:5740` |
| **GPU (NVML)** | `libnvidia-ml.so.1` (входит в драйвер NVIDIA), грузится через dlopen — только для полных данных GPU |

### Зависимости в рантайме

- **`libusb-1.0.so.0`** — бинарь линкуется динамически (см. `ldd`), без неё не
  запустится. Ставится пакетом `libusb-1.0-0`; `libudev.so.1` (поиск устройств)
  подтягивается как её зависимость.
- **`libnvidia-ml.so.1`** — нужна только для полных данных NVIDIA GPU (темп /
  обороты вентилятора / память) через NVML. Загружается `dlopen` в рантайме,
  поэтому к сборке требований не добавляет (заголовки драйвера не нужны). Если
  библиотеки нет — `pkg/sensor` молча переключается на hwmon
  (amdgpu/nvidia/nouveau/radeon): показывается только температура GPU.

## Быстрый старт

```bash
# 1. Собрать
make build

# 2. Запустить (можно без root: правило udev ниже)
./zalman-alpha2-ds
```

Бинарник: `./zalman-alpha2-ds`

### Сборка в Docker

```bash
make docker-build
```

Собирает бинарник в контейнере (`golang:1.26`, `libusb-1.0-0-dev`) и извлекает
его в `./zalman-alpha2-ds` — Go на машине не нужен. Дальше установка как
обычно:

```bash
sudo ./install.sh
```

(скрипт пропустит сборку, если бинарник уже есть).

### Флаги

| Флаг | По умолчанию | Описание |
|------|--------------|----------|
| `-interval` | `1s` | период обновления оверлея |
| `-brightness` | `100` | яркость, 10–100 (ниже 10 экран нечитаем, значение зажимается) |
| `-rotation` | `0` | поворот, градусы (0, 90, 180, 270) |

## Установка как сервис

```bash
sudo make install
```

Или вручную:

```bash
sudo ./install.sh
```

Скрипт:
1. Собирает бинарник
2. Копирует в `/usr/local/bin/zalman-alpha2-ds`
3. Устанавливает udev-правило `99-zalman-alpha2-ds.rules` (доступ к устройству
   без root, отвязка от ModemManager)
4. Устанавливает и запускает systemd-сервис `zalman-alpha2-ds.service`

### Удаление

```bash
sudo make uninstall
```

или

```bash
sudo ./install.sh uninstall
```

### Управление сервисом

```bash
systemctl status zalman-alpha2-ds
systemctl restart zalman-alpha2-ds
systemctl stop zalman-alpha2-ds
journalctl -u zalman-alpha2-ds -f    # логи
```

## udev-правило (вручную)

Если не используете `make install`:

```bash
# /etc/udev/rules.d/99-zalman-alpha2-ds.rules
SUBSYSTEM=="tty", ATTRS{idVendor}=="0483", ATTRS{idProduct}=="5740", ENV{ID_MM_DEVICE_IGNORE}="1", MODE="0666"
SUBSYSTEM=="usb", ATTRS{idVendor}=="0483", ATTRS{idProduct}=="5740", MODE="0666"

sudo udevadm control --reload-rules
sudo udevadm trigger
```

Первое правило отвязывает устройство от ModemManager, второе — даёт libusb
доступ к USB-узлу без root.

## Makefile — все команды

| Команда | Описание |
|---------|----------|
| `make` | Показать справку |
| `make build` | Собрать бинарник |
| `make run` | Собрать и запустить |
| `make test` | Запустить тесты |
| `make vet` | Go vet — проверка ошибок |
| `make fmt` | gofmt — форматирование кода |
| `make tidy` | go mod tidy — очистка зависимостей |
| `make docker-build` | Собрать бинарник в Docker |
| `make install` | Установить как systemd-сервис (sudo) |
| `make uninstall` | Удалить сервис и файлы (sudo) |
| `make clean` | Удалить бинарник |

## Структура

```
zalman-alpha2-ds-display-driver/
├── main.go                   — main loop, graceful shutdown, hot-plug + backoff
├── pkg/
│   ├── display/              — драйвер дисплея HWCX-TECH 320×320 (libusb/gousb)
│   │   ├── handshake.go      — CDC-init, токен, ACK, авто-восстановление
│   │   ├── background.go     — фон: статика / стрим / тема, keep-alive
│   │   ├── overlay.go        — RLE-оверлей: Set/Update/Clear
│   │   ├── command.go        — CMD 08: яркость / поворот
│   │   └── display.go        — интерфейс Display, типы
│   ├── theme/                — формат .th: Pack/Parse (magic/trailer/таблица)
│   ├── sensor/               — датчики: CPU (thermal_zone/hwmon), GPU (NVML + hwmon fallback), RAM, DISK
│   ├── status/               — рендер: Snapshot датчиков → строки с полосами → RLE
│   ├── canvas/               — растровый холст 320×320 + текст, бары (HeatColor)
│   ├── rle/                  — кодирование изображения в RLE-поток
│   └── assets/               — встроенные фоны (JPEG) и тема cat.th
├── docs/
│   ├── ZALMAN_ALPHA2_DS_PROTOCOL_RU.md
│   ├── ZALMAN_ALPHA2_DS_PROTOCOL_EN.md
│   └── images/                — скриншоты кадра статуса (display-status.png)
├── main_test.go               — тесты run()/reconnect на фейковом Display
├── 99-zalman-alpha2-ds.rules — udev-правило
├── zalman-alpha2-ds.service  — systemd unit
├── install.sh                — скрипт установки (udev + systemd)
├── Dockerfile                — сборка бинарника в контейнере (libusb)
├── Makefile
├── go.mod
├── LICENSE
└── README.en.md
```

## Тесты

```bash
make test
```

- `pkg/display` — живые тесты на подключённом устройстве: handshake, загрузка
  фона, темы, оверлей, команды (нужны права на USB-узел, см. udev-правило)
- `pkg/sensor` — обнаружение `x86_pkg_temp` / hwmon CPU, GPU и максимум
  температур по нескольким картам
- `pkg/theme` — упаковка/распаковка `.th`, контрольные суммы magic/trailer

## Как работает

1. **Handshake** — находит устройство по VID:PID `0483:5740`, переводит порт
   на 1 Мбит/с (SET_LINE_CODING/SET_CONTROL_LINE_STATE), шлёт VRFY0/VRFY1,
   токен с контрольными байтами и ACK. Если устройство перестало отвечать —
   USB port reset и повторная инициализация.

2. **Подготовка** — яркость, поворот (персистентный), чёрный фон для оверлея.

3. **Keep-alive** — каждые 500 мс шлётся команда яркости `08 FF <уровень>`
   (по умолчанию `0x64` = 100, уровень из `-brightness` сохраняется), иначе
   подсветка гаснет через ~1 с.

4. **Оверлей** — каждые `-interval` секунд (по умолчанию 1 с) `render()` читает
   датчики (CPU temp/load/модель, RAM, DISK, GPU temp/вентилятор/память) в
   `status.Snapshot`, рисует на холсте строки с полосами (heat-цвет) и шлёт
   кадр через `SetOverlay`. Нет датчика — нет строки (hwmon-GPU покажет только
   температуру).

5. **Hot-plug** — при ошибке записи (отключение USB) — reconnect с
   exponential backoff (1 s → 30 s); сигналы SIGINT/SIGTERM завершают процесс
   корректно.

6. **Логи** — `log/slog` в stderr, подхватываются `journalctl`.

## Лицензия

WTFPL — делай с этим кодом всё, что хочешь. [LICENSE](LICENSE)
