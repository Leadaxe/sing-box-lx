# VPN-SSID на OpenWrt — установщик

> 🌐 English version: **[README.md](README.md)**.

Установщик добавляет на роутер с OpenWrt отдельный Wi-Fi; весь его трафик идёт через ядро sing-box-lx на самом роутере. Основная сеть от ядра не зависит: ошибка в конфиге не отрежет SSH и LAN.

> 📖 Ручная сборка того же сегмента по шагам: [VPN-SSID поверх lxd-демона](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/openwrt-vpn-ssid.ru.md).
> Демон, `daemon.json`, сопряжение, телеметрия: [Демон lxd](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.ru.md).

```
SSID → мост → tun (auto_route + include_interface) → ядро sing-box → upstream
```

Проверено на RouteRich AX3000 (форк OpenWrt 24.10, mediatek/filogic, aarch64).

## Оглавление

- [Требования](#требования)
- [Установка](#установка)
- [Сразу после установки](#сразу-после-установки)
- [Рецепты](#рецепты)
  - [Добавить/отозвать клиента](#добавитьотозвать-клиента)
  - [Проверить сегмент без реального клиента](#проверить-сегмент-без-реального-клиента)
  - [Проверить fail-closed](#проверить-fail-closed)
  - [Убедиться, что основная сеть не затронута](#убедиться-что-основная-сеть-не-затронута)
  - [Кто сейчас в сегменте и через какой SSID](#кто-сейчас-в-сегменте-и-через-какой-ssid)
  - [Замерить нагрузку и потолок скорости](#замерить-нагрузку-и-потолок-скорости)
  - [Служба и логи](#служба-и-логи)
  - [Память на маленьком роутере](#память-на-маленьком-роутере)
  - [Снять и восстановить бэкап](#снять-и-восстановить-бэкап)
  - [Снести всё установленное](#снести-всё-установленное)
- [Имя и адрес туннеля должны совпадать с правилами firewall](#имя-и-адрес-туннеля-должны-совпадать-с-правилами-firewall)
- [Особенности OpenWrt, которые учитывает скрипт](#особенности-openwrt-которые-учитывает-скрипт)
- [Производительность](#производительность)

## Требования

- OpenWrt 22.03+ с fw4/nftables (форки с `ID="openwrt"` в `/etc/os-release` подходят) и dnsmasq;
- ~100 МБ свободного места (бинарь 75–90 МБ). На aarch64 и mipsel, если на overlay тесно, установщик предлагает вместо него копию, сжатую UPX (~17 МБ на флеше, больше RAM, старт 15–20 с на mipsel); на остальных маленькому overlay нужен extroot;
- архитектура из релизов форка: aarch64, x86_64, armv7l, mips, mipsel, i686 (SSE2, Pentium 4 и новее), riscv64.

## Установка

Первым делом установщик снимает полный бэкап роутера в `/root/backup-pre-lxd-<дата>.tar.gz`. Он делает это один раз, до любых изменений; повторные запуски эту копию сохраняют. Из этого файла [скрипт сноса](#снести-всё-установленное) умеет откатить роутер (`--restore`). После установки заберите копию на компьютер — на случай, если роутер станет недоступен; sftp на роутере нет, поэтому потоком:

```bash
ssh root@РОУТЕР 'cat /root/backup-pre-lxd-*.tar.gz' > backup-pre-lxd.tar.gz
```

Зайдите на роутер (`ssh root@РОУТЕР`) и выполните:

```bash
wget -O /tmp/lxd-setup.sh https://raw.githubusercontent.com/Leadaxe/sing-box-lx/lx/scripts-lx/openwrt/lxd-openwrt-setup-ru.sh && sh /tmp/lxd-setup.sh
```

Скрипт напечатает заголовок проверки системы и начнёт задавать вопросы. Если `wget` выдаёт ошибку SSL, выполните `opkg install ca-bundle libustream-mbedtls` и повторите.

Если у роутера нет прямого доступа к GitHub, доставьте файл с компьютера и запустите через `ssh -t`. Скрипту нужен терминал: без него он останавливается с ошибкой про `/dev/tty`.

```bash
curl -fsSL https://raw.githubusercontent.com/Leadaxe/sing-box-lx/lx/scripts-lx/openwrt/lxd-openwrt-setup-ru.sh | ssh root@РОУТЕР 'cat > /tmp/lxd-setup.sh'
```

```bash
ssh -t root@РОУТЕР 'sh /tmp/lxd-setup.sh'
```

Из локальной копии репозитория первая команда — `ssh root@РОУТЕР 'cat > /tmp/lxd-setup.sh' < lxd-openwrt-setup-ru.sh`.

Скрипт спрашивает:

1. пароль Wi-Fi (предлагает найденный в существующих сетях);
2. SSID для 5 ГГц;
3. нужна ли вторая сеть на 2.4 ГГц;
4. сеть сегмента (предлагает свободную /24);
5. имя tun-интерфейса;
6. адрес туннеля;
7. DNS-сервер для клиентов (предлагает `8.8.8.8`);
8. имя моста;
9. нужен ли доступ к управлению из WAN (по умолчанию нет).

Ещё он спросит про уже установленный бинарь, про сжатую UPX копию, если места мало, и про другие адреса роутера, на которых слушать, например адрес WireGuard. Остальное скрипт делает сам: качает бинарь со сверкой sha256, поднимает мост, DHCP, firewall и службу procd, выпускает invite.

Радио поднимается последним шагом, по нажатию Enter: к этому времени invite уже напечатан, и обрыв Wi-Fi не прервёт скрипт раньше.

Сводка печатается и сохраняется в `/root/lxd-setup-summary.txt` (chmod 600: там код сопряжения и пароль Wi-Fi). Строк invite столько, сколько адресов слушает демон. Строки, которые нужны для лаунчера:

```
Pair invite:     <LAN-адрес-роутера>:19091#<отпечаток-сервера>#<КОД>
tun name:            lxd-tun0
tun address:         172.16.0.1/30
include_interface:   br-lxdvpn              (в UI лаунчера — поле "LAN interfaces")
```

После установки ядро запущено на каркасном конфиге: сегмент работает, но выходит напрямую через WAN. Боевой upstream вы заливаете из лаунчера одним apply; сеть, firewall и Wi-Fi при этом не меняются.

Во всех рецептах ниже — имена по умолчанию (`br-lxdvpn`, `lxd-tun0`, служба `sing-box-lxd`). Если при установке вы задали свои, подставьте значения из сводки.

---

## Сразу после установки

### 1. Сопрягите лаунчер

Лаунчер — [singbox-launcher](https://github.com/Leadaxe/singbox-launcher), скачайте его со страницы релизов. В нём откройте вкладку **Remote** → кнопка **+ Add** → диалог «Add remote machine»:

- **Name** — любое имя (пустое = адрес);
- **Invite** — строка из сводки целиком (`адрес#отпечаток#код`). Адрес в ней — LAN-адрес роутера; по отпечатку лаунчер пинит TLS-сертификат демона;
- **Platform** — `linux`, **Architecture** — архитектура роутера (aarch64 → `arm64`);
- **Add**.

Код регистрирует одного клиента и сгорает, когда его приняли. Новый invite заменяет неиспользованный. Если сопряжение не прошло, выпустите новый invite (`sing-box lxd client add`, [рецепт](#добавитьотозвать-клиента)) и вставьте свежую строку.

![Диалог Add remote machine](img/launcher-add-remote.png)

> ⚠️ Код живёт в памяти процесса. Если демон перезапустится до ввода кода, сопряжение ответит
> `enroll: no active enrollment code`. Выпустите invite заново и не перезапускайте демон, пока он не введён.

### 2. Залейте боевой конфиг

Из лаунчера, через Config Wizard.

Вкладка **Target**:

- **Config target** — `Remote machine`;
- **Target OS** — `linux`, **Target architecture** — архитектура роутера (aarch64 → `arm64`);
- **Gateway mode (share to LAN)** — включите;
- **LAN interfaces (include_interface)** — мост из сводки (`br-lxdvpn`).

![Config Wizard, вкладка Target](img/wizard-target.png)

Вкладка **Settings**, блок TUN:

- **Enable TUN** — включите;
- **TUN interface name** — имя из сводки (`lxd-tun0`): к нему привязан firewall на роутере;
- **TUN interface addresses** — адрес из сводки (`172.16.0.1/30`): к нему привязано firewall-правило `sbtun_tcp`;
- **TUN strict route** — выключен; **TUN stack** — `system`; MTU — можно оставить предложенный.

![Config Wizard, вкладка Settings — блок TUN](img/wizard-settings-tun.png)

В итоге tun-inbound должен нести значения из сводки:

```json
{
  "type": "tun",
  "interface_name": "lxd-tun0",
  "address": ["172.16.0.1/30"],
  "auto_route": true,
  "include_interface": ["br-lxdvpn"],
  "stack": "system"
}
```

> ⚠️ `include_interface` ограничивает перехват одним мостом. Без него `auto_route` уводит в туннель весь
> роутер, а с `br-lan` — всю домашнюю сеть. Впишите сюда мост VPN-сегмента.

### 3. Проверьте, что сегмент работает

Подключитесь телефоном к новому SSID и откройте любой сайт: страница открывается. Если реального клиента нет, поднимите [виртуальный](#проверить-сегмент-без-реального-клиента) на роутере.

---

## Рецепты

### Добавить/отозвать клиента

```bash
sing-box lxd client add --name <имя>
sing-box lxd client list
sing-box lxd client remove <имя>
```

`--state-dir` не нужен: `client`-подкоманды сами находят state установленной службы (по `daemon.json` в платформенном дефолте; на OpenWrt это `/etc/sing-box-lxd/state`). Флаг понадобится только при нестандартном пути.

Команды работают только с loopback; по сети демон отвечает `403 operator routes are loopback-only`. Поэтому `127.0.0.1` должен стоять первым в `listen.address` либо адресом должен быть `0.0.0.0`; скрипт так и настраивает. Между `add` и вводом кода демон не перезапускайте.

### Проверить сегмент без реального клиента

Виртуальный клиент в мосту сегмента проверяет всё, включая fail-closed, и не мешает живым пользователям:

```bash
opkg install kmod-veth        # в базовой прошивке его нет
cat > /tmp/dc.sh <<'EOF'
#!/bin/sh
case "$1" in bound) ip addr add $ip/$subnet dev $interface; ip route add default via $router;; esac
exit 0
EOF
chmod +x /tmp/dc.sh

ip link add v0 type veth peer name v1
ip netns add t && ip link set v1 netns t
ip link set v0 master br-lxdvpn && ip link set v0 up
ip netns exec t ip link set v1 up
mkdir -p /etc/netns/t && echo "nameserver 8.8.8.8" > /etc/netns/t/resolv.conf
ip netns exec t udhcpc -i v1 -n -q -f -s /tmp/dc.sh     # получил адрес?
ip netns exec t wget -qO- http://api.ipify.org           # внешний IP = upstream?

# убрать за собой
ip netns del t; ip link del v0; rm -rf /etc/netns/t /tmp/dc.sh
```

Свой `resolv.conf` для netns обязателен: иначе он наследует `127.0.0.1` роутера, которого внутри netns нет.

### Проверить fail-closed

```bash
/etc/init.d/sing-box-lxd stop
# из сегмента: ping и TCP не работают, через WAN ничего не выходит
/etc/init.d/sing-box-lxd start
# ядро поднялось из last_good, клиент снова в сети
```

### Убедиться, что основная сеть не затронута

```bash
ip rule | head -3
# 9000: from all iif br-lxdvpn goto 9002   ← только сегмент уходит в туннель
# 9001: from all goto 9010                 ← всё остальное мимо, в main

ip route get 8.8.8.8 from <адрес-клиента-в-LAN> iif br-lan    # → через WAN, как раньше
```

### Кто сейчас в сегменте и через какой SSID

```bash
cat /tmp/dhcp.leases                                   # IP → MAC → имя устройства
for i in $(iw dev | awk '$1=="Interface"{print $2}'); do
  echo "$i ($(iwinfo $i info | grep -o 'ESSID: ".*"'))"
  iw dev $i station dump | grep Station
done
```

Связка идёт по MAC: lease даёт имя, `station dump` — на каком AP, `iwinfo` — какой у AP SSID.

### Замерить нагрузку и потолок скорости

```bash
TUN=lxd-tun0                  # имя из сводки
P=$(pgrep -f "^/usr/bin/sing-box lxd" | head -1)
read _ u1 n1 s1 i1 w1 q1 sq1 _ < /proc/stat; A=$(awk '{print $14+$15}' /proc/$P/stat)
R1=$(cat /sys/class/net/$TUN/statistics/rx_bytes)
sleep 10
read _ u2 n2 s2 i2 w2 q2 sq2 _ < /proc/stat; B=$(awk '{print $14+$15}' /proc/$P/stat)
R2=$(cat /sys/class/net/$TUN/statistics/rx_bytes)
T=$(( (u2+n2+s2+i2+w2+q2+sq2)-(u1+n1+s1+i1+w1+q1+sq1) ))
awk -v d=$((B-A)) -v t=$T -v c=$(grep -c ^processor /proc/cpuinfo) \
    -v r=$((R2-R1)) 'BEGIN{printf "sing-box: %.1f%% ядра при %.1f Мбит/с\n", d*100/t*c, r*8/10/1e6}'
```

### Служба и логи

```bash
/etc/init.d/sing-box-lxd status | restart | stop | start
logread | grep sing-box | tail -20        # системный лог
tail -f /tmp/lxd.log                      # собственный лог демона, ротация своя, при ребуте теряется
sing-box lxd update --dry-run             # установленный и доступный релиз
sing-box lxd update                       # обновить ядро и перезапустить (то же делает кнопка Update лаунчера)
```

**Хуки жизненного цикла.** Демон создаёт `/etc/sing-box-lxd/state/hooks/` с четырьмя
скриптами-заготовками — `pre_start`, `post_start`, `post_reload`, `post_stop` — и вызывает
их при старте, перезагрузке конфига и остановке ядра, когда в `daemon.json` есть `"hooks": {"enabled": true}`
(нетронутая заготовка пропускается как «не настроено»). Скрипт получает факты в окружении
(`LXD_EVENT`, `LXD_REASON`, `LXD_TUN_ADDRESS`, `LXD_TUN_INTERFACE`, …); типичная задача —
направить резолвер роутера на tun и вернуть обратно. Владельцем каталога должен
оставаться root, без записи для group/other: демон проверяет это перед каждым запуском. Init-скрипт
ставит `term_timeout 50`, чтобы procd по своему сроку 5 с не убил ни закрывающееся ядро,
ни `post_stop`.
Подробности — в
[гайде по демону](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.ru.md#6a-хуки-демон-вызывает-скрипты-админа-при-смене-состояния-ядра).

### Память на маленьком роутере

Служба запускается с `GOMEMLIMIT` (RAM/3 в границах 64..512 MiB, считается при установке) и `GOGC=50`: Go GC держит кучу ниже лимита, и дело не доходит до OOM-killer'а Linux, который вешает роутер. Оба значения — в `/etc/init.d/sing-box-lxd` (`procd_set_param env`); чтобы изменить их, поправьте файл и выполните `restart`.

Сервис `oom-killer` в ядре sing-box — вторая линия: он меряет RSS процесса и сбрасывает соединения, когда RSS подходит к `memory_limit`. На роутере с 256 МБ ставьте `memory_limit` 120 МБ: лимит 260 МБ там не сработает никогда. Прежде чем менять, проверьте, что причина в памяти: `logread | grep -i "out of memory"`.

Apply и rollback конфига — из лаунчера: им нужен сертификат сопряжённого клиента, `curl` без него получает `client certificate not trusted`.

### Снять и восстановить бэкап

```bash
# снять (на роутере нет sftp-server, поэтому потоком)
ssh root@РОУТЕР 'sysupgrade -b /tmp/bk.tar.gz >/dev/null 2>&1; cat /tmp/bk.tar.gz' > backup.tar.gz
ssh root@РОУТЕР 'rm /tmp/bk.tar.gz'

# восстановить: сверка архива, restore и ребут отвязаны от терминала —
# ребут рвёт SSH-сессию, и цепочка не должна умереть вместе с ней
ssh root@РОУТЕР 'cat > /tmp/bk.tar.gz' < backup.tar.gz
ssh root@РОУТЕР 'tar -tzf /tmp/bk.tar.gz >/dev/null && ( sysupgrade -r /tmp/bk.tar.gz && sleep 2 && reboot ) >/dev/null 2>&1 </dev/null &'
```

Бинарь и state попадают в бэкап, потому что скрипт внёс их в `/etc/sysupgrade.conf`.

> ⚠️ Восстановление бэкапа, снятого до установки, — не полная чистка. Бинарь, init-скрипт и state остаются, и
> строки в `/etc/sysupgrade.conf` тоже: файл, не изменённый относительно прошивки, в бэкап не попадает.
> Сначала запустите [скрипт сноса](#снести-всё-установленное), он убирает и то и другое.

### Снести всё установленное

```bash
wget -O /tmp/lxd-uninstall.sh https://raw.githubusercontent.com/Leadaxe/sing-box-lx/lx/scripts-lx/openwrt/lxd-openwrt-uninstall-ru.sh && sh /tmp/lxd-uninstall.sh
```

Скрипт [lxd-openwrt-uninstall-ru.sh](lxd-openwrt-uninstall-ru.sh) находит имя сегмента по forwarding в зону `sbtun`, останавливает и удаляет службу, state и uci-секции, перезагружает network/firewall/dnsmasq и в конце перезапускает радио. В конце он сообщает, что сегмент снесён, а основная сеть не затронута. Он убирает и после установки, оборванной на любом шаге.

Два флага:

- `--yes` не задаёт вопросов, для запуска без tty;
- `--restore` вместо сноса uci-секций восстанавливает конфиги из бэкапа, снятого установщиком (`/root/backup-pre-lxd-*.tar.gz`), и перезагружает роутер.

Файлы демона и строки в `sysupgrade.conf` удаляются в обоих режимах.

Имена секций выводятся из моста: `br-lxdvpn` → `lxdvpn`. Если сносите руками, выполните `ifdown` до удаления uci-секций и `/etc/init.d/network reload` после. Без этого netifd не узнает об удалении, мост останется, и повторная установка остановится: интерфейс уже существует.

---

## Имя и адрес туннеля должны совпадать с правилами firewall

Правила firewall привязаны к двум полям конфига ядра. Любой залитый конфиг, в том числе из лаунчера, может их сменить; правила, привязанные к старым значениям, тогда перестают совпадать, а ядро об ошибке не сообщает.

| Что в конфиге ядра | Связано с | Симптом рассинхрона |
|---|---|---|
| `interface_name` | `firewall.sbtun.device` | сегмент вообще без интернета (зона пуста) |
| `address` | `firewall.sbtun_tcp.dest_ip` | `connection refused` на TCP при живых ICMP и DNS: пинги идут, ни одна страница не открывается |

Сверьте обе стороны и поправьте правило:

```bash
ip addr show lxd-tun0 | grep inet                          # адрес туннеля сейчас
uci show firewall.sbtun.device firewall.sbtun_tcp.dest_ip  # что в firewall
nft list ruleset | grep Allow-sbtun-systemstack-tcp        # packets 0 при живом трафике = промах

uci set firewall.sbtun_tcp.dest_ip='<новый адрес>'
uci commit firewall && fw4 reload
```

Правило по адресу нужно потому, что установщик пишет `"stack": "system"`. На линии 1.15 уберите ключ `stack` из tun-inbound'а: ядро перейдёт на собственный TCP/IP-стек sing-tun, будет обрабатывать TCP само, и правило `sbtun_tcp` не нужно. `"stack": "gvisor"` и `"mixed"` дают там то же самое: gVisor в сборку не входит. На линии 1.14 это делает `"stack": "gvisor"`, ценой более высокой нагрузки на CPU. Привязка по имени остаётся при любом стеке.

На линии 1.15 сам ключ `stack` устарел: `"system"` работает как раньше, ядро при старте пишет предупреждение; апстрим убирает ключ в 1.17.

## Особенности OpenWrt, которые учитывает скрипт

- **`bridge_empty=1`** обязателен для моста без ethernet-портов: Wi-Fi-AP подключаются к нему позже, при старте hostapd. Без флага netifd мост не поднимет.
- **`nohup` в busybox нет.** Фоновый запуск — `cmd >/log 2>&1 </dev/null &`.
- **`xxd` и `od` в busybox нет.** Секрет даёт `openssl rand -hex 32`, без openssl — `hexdump`.
- **`ID` из `/etc/os-release`, а не `DISTRIB_ID`.** Форки пишут в `DISTRIB_ID` своё имя (у RouteRich там `RouteRich`), а `ID="openwrt"` сохраняют.
- **`127.0.0.1` рядом с `0.0.0.0` в `listen.address` останавливает демон** с ошибкой `bind: address already in use`. `0.0.0.0` пишется один, loopback он покрывает.
- **Установщик берёт последний стабильный релиз**, как и `sing-box lxd update`. Пререлиз ставится потом командой `sing-box lxd update --prerelease`; на более старую версию обновление не возвращает.
- **`/tmp` — это RAM.** Установщик держит там только архив на 20–30 МБ, а бинарь распаковывает сразу на флеш. Если старый и новый бинарь вместе на флеш не помещаются, старый удаляется первым.
- **`wget` на OpenWrt — это `uclient-fetch`.** Без `-O` он сохраняет ассет GitHub после редиректа под именем из конечного URL.
- **`wifi reload` рвёт SSH-сессию по Wi-Fi.** Поэтому он идёт последним шагом, после того как invite выпущен и сводка сохранена.
- **Рестарт dnsmasq роняет DNS всего LAN** на секунду.

## Производительность

Замер на RouteRich AX3000 (Cortex-A53, 2 ядра, без аппаратного AES), выход через VLESS+Reality:

| Нагрузка | Трафик | CPU процесса sing-box |
|---|---|---|
| простой | 0 | ~1% ядра CPU |
| средняя | 45 Мбит/с | ~33% ядра |
| потолок | ~70 Мбит/с | 94% ядра |

Предел ставит шифрование на CPU. Основной Wi-Fi сохраняет полную скорость: его трафик идёт мимо ядра sing-box, через аппаратный offload.
