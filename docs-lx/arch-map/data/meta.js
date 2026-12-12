// Snapshot the map describes. After every upstream sync: bump the SHAs,
// run tools/refs.py, fix whatever it reports. See README.md.
window.ARCHMAP = {
  meta: {
    line: "1.15",
    date: "2026-12-12",
    repos: {
      core: { url: "https://github.com/Leadaxe/sing-box-lx", sha: "7db089c504462bca72798e26fec120b3000c0c36" },
      tun: { url: "https://github.com/Leadaxe/sing-tun-lx", sha: "79342845891af8745ddac8f2ae400079671afcb3", label: "sing-tun/" },
      // The Android app, two views into one repository. Its develop branch
      // still builds against the 1.14 core line.
      kt: { url: "https://github.com/Leadaxe/LxBox", sha: "d8bf9d0aed45953602422cdd7499227dd9696acc", base: "app/android/app/src/main/kotlin/com/leadaxe/lxbox/vpn/", label: "LxBox · " },
      dart: { url: "https://github.com/Leadaxe/LxBox", sha: "d8bf9d0aed45953602422cdd7499227dd9696acc", base: "app/lib/", label: "LxBox · lib/" }
    }
  },
  // First screen of the panel. go: a location hash to open, or "lx" for the lx-only switch.
  intro: {
    title: "С чего начать",
    cards: [
      { t: "Проследите одно соединение", d: "Сценарий «TCP через TUN»: от пакета браузера до ответа сайта.", go: "s=tcp-tun:1" },
      { t: "Посмотрите, как ядро живёт в Android", d: "Сценарий «Запуск на Android»: от кнопки на экране через Dart и Kotlin в Go и обратно.", go: "s=android:1" },
      { t: "Разберите подмену адресов", d: "Сценарий «Пакеты в туннель»: как стек пересылает пакеты без сборки соединения.", go: "s=flow:1" },
      { t: "Посмотрите, что добавили мы", d: "Переключатель «только lx» оставит на карте наши добавления к апстримному sing-box.", go: "lx" }
    ],
    how: [
      "Слои идут сверху вниз в том порядке, в котором их проходит трафик: приложение, вход, сетевой стек, маршрутизация, выход, сеть. Рамка «Ядро» отделяет наш код от того, что снаружи. Слой «Каркас» трафик не обрабатывает: он собирает и запускает остальные.",
      "Нажмите на узел, чтобы прочитать, что он делает и где его код. Нажмите на название слоя, чтобы увидеть слой целиком. В сценарии шаги листаются стрелками, пробел запускает и останавливает показ."
    ]
  },
  layers: [],
  scenarios: [],
  refs: {}
};
