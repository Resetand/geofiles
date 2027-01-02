# GeoIP и GeoSite для Xray и sing-box

Готовые списки доменов и IP-адресов для маршрутизации трафика. С их помощью можно, например, направить через прокси только трафик отдельных сервисов или сайтов, заблокированных в России.

## Скачать

По этим ссылкам доступна последняя сборка. Списки обновляются автоматически.

| Клиент | Файл | Что внутри |
| --- | --- | --- |
| Xray | [geosite.dat](https://resetand.github.io/geofiles/geosite.dat) | Все категории доменов |
| Xray | [geoip.dat](https://resetand.github.io/geofiles/geoip.dat) | Все категории IP-адресов и подсетей |
| sing-box | [sing-box.zip](https://github.com/Resetand/geofiles/releases/latest/download/sing-box.zip) | Все категории в отдельных файлах SRS |

В sing-box можно подключить [отдельные категории](#как-подключить-категорию) по прямым ссылкам. Скачивать архив для этого не нужно.

## Откуда берутся правила

**GeoSite** включает домены из [russia-blocked-geosite](https://github.com/runetfreedom/russia-blocked-geosite). Там собраны категории сервисов из [V2Fly](https://github.com/v2fly/domain-list-community/tree/master/data), списки рекламных доменов и данные о блокировках от [antifilter.download](https://antifilter.download/) и [re:filter](https://github.com/1andrevich/Re-filter-lists).

В этом проекте к GeoSite добавлены [собственные категории](rules/define) и [дополнительные домены для существующих категорий](rules/extend). Эти изменения входят и в `geosite.dat`, и в правила sing-box.

**GeoIP** берется из [russia-blocked-geoip](https://github.com/runetfreedom/russia-blocked-geoip) без изменений. В него входят заблокированные в России IP-адреса и подсети, а также сети отдельных сервисов, например Google, Cloudflare и Telegram.

## Как подключить категорию

В Xray укажите ссылки на DAT в настройках обновления клиента или скачайте файлы вручную. В правилах маршрутизации используйте имя категории с префиксом `geosite:` или `geoip:`. В sing-box скопируйте ссылку на нужный SRS в настройки удаленного набора правил.

Например, категория `ru-blocked` содержит домены и IP-адреса ресурсов, заблокированных в России.

| Что проверять | Xray | sing-box |
| --- | --- | --- |
| Домен | `geosite:ru-blocked` | [geosite-ru-blocked.srs](https://resetand.github.io/geofiles/sing-box/geosite-ru-blocked.srs) |
| IP-адрес | `geoip:ru-blocked` | [geoip-ru-blocked.srs](https://resetand.github.io/geofiles/sing-box/geoip-ru-blocked.srs) |
| Домен или IP-адрес | Два отдельных правила | [geo-ru-blocked.srs](https://resetand.github.io/geofiles/sing-box/geo-ru-blocked.srs) |

Объединенные файлы `geo-*.srs` доступны для категорий, которые есть и в GeoSite, и в GeoIP. У некоторых категорий есть отдельные списки по меткам. Например, `@ads` обозначает рекламные домены.

Для других категорий найдите нужный путь по имени в [списке всех файлов](https://resetand.github.io/geofiles/manifest.json) и добавьте его к `https://resetand.github.io/geofiles/`. Например, путь `sing-box/geosite-ru-blocked.srs` даст такую ссылку.

```text
https://resetand.github.io/geofiles/sing-box/geosite-ru-blocked.srs
```

## Предыдущие версии

При изменении правил в [Releases](https://github.com/Resetand/geofiles/releases) появляется новая версия. Для отката выберите релиз по дате и подключите нужные файлы локально. В `manifest.json` указаны контрольные суммы SHA-256 для обоих DAT и каждого файла внутри ZIP.

### Если вы используете ветку build

[Ветка build](https://github.com/Resetand/geofiles/tree/build) заморожена. Старые ссылки работают, но файлы по ним больше не обновляются. Замените в ссылке `https://raw.githubusercontent.com/Resetand/geofiles/build/` или `https://github.com/Resetand/geofiles/raw/refs/heads/build/` на `https://resetand.github.io/geofiles/`. Путь к файлу оставьте прежним.

При переходе проверьте маршруты Xray для [дополненных категорий](rules/extend). Раньше дополнительные домены попадали только в sing-box. Теперь они входят и в `geosite.dat`.

---

Проект основан на [runetfreedom/russia-v2ray-rules-dat](https://github.com/runetfreedom/russia-v2ray-rules-dat).
