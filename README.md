# GeoIP и GeoSite для Xray и sing-box

Готовые списки доменов и IP-адресов для маршрутизации трафика. Например, с их помощью можно направить через прокси только трафик отдельных сервисов или сайтов, заблокированных в России.

Для [Xray](#xray) доступны два файла со всеми категориями. В [sing-box](#sing-box) можно подключить отдельные категории по прямым ссылкам или скачать все правила одним архивом. Оба формата используют одни и те же списки.

## Откуда берутся правила

**GeoSite** включает домены из [russia-blocked-geosite](https://github.com/runetfreedom/russia-blocked-geosite). Там собраны категории сервисов из [V2Fly](https://github.com/v2fly/domain-list-community/tree/master/data), списки рекламных доменов и данные о блокировках от [antifilter.download](https://antifilter.download/) и [re:filter](https://github.com/1andrevich/Re-filter-lists). Например, `ru-blocked` включает заблокированные в России домены, а `ru-available-only-inside` - домены, доступные только из России.

Здесь к GeoSite добавлены [собственные категории](rules/define), в том числе [T3 Code](rules/define/t3code) и [Apple Fitness+](rules/define/apple-fitness). Для [OpenAI](rules/extend/openai), [GitHub Copilot](rules/extend/github-copilot) и [других сервисов](rules/extend) список доменов расширен. Эти изменения доступны в обоих клиентах.

**GeoIP** берется из [russia-blocked-geoip](https://github.com/runetfreedom/russia-blocked-geoip) без изменений. В него входят заблокированные в России IP-адреса и подсети, а также сети отдельных сервисов, например Google, Cloudflare и Telegram.

## Xray

| Скачать | Что внутри | Примеры в правилах маршрутизации |
| --- | --- | --- |
| [geosite.dat](https://resetand.github.io/geofiles/geosite.dat) | Домены | `geosite:ru-blocked`, `geosite:t3code` |
| [geoip.dat](https://resetand.github.io/geofiles/geoip.dat) | IP-адреса и подсети | `geoip:ru-blocked`, `geoip:telegram` |

Укажите эти ссылки в настройках обновления Geo-файлов вашего клиента или скачайте файлы вручную. Чтобы сохранить штатный список доменов, положите новый файл рядом под другим именем, например `resetand-geosite.dat`. Тогда для T3 Code используйте `ext:resetand-geosite.dat:t3code`.

## sing-box

Скопируйте ссылку на нужный файл в настройки клиента или [скачайте все категории в sing-box.zip](https://github.com/Resetand/geofiles/releases/latest/download/sing-box.zip).

| Что нужно | Пример для скачивания |
| --- | --- |
| Домены категории | [geosite-t3code.srs](https://resetand.github.io/geofiles/sing-box/geosite-t3code.srs) |
| Только домены с определенной меткой, например `ads` | [geosite-openai@ads.srs](https://resetand.github.io/geofiles/sing-box/geosite-openai@ads.srs) |
| IP-адреса и подсети категории | [geoip-telegram.srs](https://resetand.github.io/geofiles/sing-box/geoip-telegram.srs) |
| Домены или IP-адреса, если категория есть в обоих списках | [geo-ru-blocked.srs](https://resetand.github.io/geofiles/sing-box/geo-ru-blocked.srs) |

Чтобы найти другую категорию, откройте [список всех файлов](https://resetand.github.io/geofiles/manifest.json) и найдите ее по имени. Добавьте путь из списка к `https://resetand.github.io/geofiles/`. Например, для OpenAI получится [https://resetand.github.io/geofiles/sing-box/geosite-openai.srs](https://resetand.github.io/geofiles/sing-box/geosite-openai.srs).

<details>
<summary>Пример подключения T3 Code в конфигурации sing-box</summary>

Добавьте этот объект в `route.rule_set`. В правиле маршрутизации укажите `"rule_set": "t3code"`.

```json
{
  "type": "remote",
  "tag": "t3code",
  "format": "binary",
  "url": "https://resetand.github.io/geofiles/sing-box/geosite-t3code.srs"
}
```

</details>

## Обновления и предыдущие версии

Списки обновляются автоматически. По прямым ссылкам выше доступна последняя опубликованная сборка.

Когда правила меняются, в [Releases](https://github.com/Resetand/geofiles/releases) появляется новая версия. В каждом релизе можно скачать `geosite.dat`, `geoip.dat` и `sing-box.zip` по отдельности. В `manifest.json` указаны контрольные суммы SHA-256 для обоих DAT и каждого файла внутри ZIP.

Чтобы вернуться к предыдущей версии, выберите релиз по дате и подключите нужные файлы локально.

### Если вы используете ветку build

[Ветка build](https://github.com/Resetand/geofiles/tree/build) заморожена. Старые ссылки работают, но файлы по ним больше не обновляются. Замените в ссылке `https://raw.githubusercontent.com/Resetand/geofiles/build/` или `https://github.com/Resetand/geofiles/raw/refs/heads/build/` на `https://resetand.github.io/geofiles/`. Путь к файлу оставьте прежним.

При переходе проверьте маршруты Xray для [дополненных категорий](rules/extend). Раньше дополнительные домены попадали только в sing-box. Теперь они входят и в `geosite.dat`.

---

Проект основан на [runetfreedom/russia-v2ray-rules-dat](https://github.com/runetfreedom/russia-v2ray-rules-dat).
