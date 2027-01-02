# geofiles

Общие списки для Xray и sing-box. Сборщик объединяет [GeoSite](https://github.com/runetfreedom/russia-blocked-geosite) с локальными правилами и из результата создаёт DAT и отдельные SRS. [GeoIP](https://github.com/runetfreedom/russia-blocked-geoip) копируется в DAT без изменений и используется для IP-правил SRS.

## Скачать

| Файл | Постоянная ссылка |
|---|---|
| Доменные категории Xray | [geosite.dat](https://resetand.github.io/geofiles/geosite.dat) |
| IP-категории Xray | [geoip.dat](https://resetand.github.io/geofiles/geoip.dat) |
| Домены T3 Code для sing-box | [geosite-t3code.srs](https://resetand.github.io/geofiles/sing-box/geosite-t3code.srs) |
| Все пути и контрольные суммы SHA-256 | [manifest.json](https://resetand.github.io/geofiles/manifest.json) |

Для sing-box укажи URL конкретного файла. Например, для [T3 Code](rules/define/t3code) подойдёт такой элемент `route.rule_set`.

```json
{
  "type": "remote",
  "tag": "t3code",
  "format": "binary",
  "url": "https://resetand.github.io/geofiles/sing-box/geosite-t3code.srs"
}
```

Для Xray с этим `geosite.dat` используй `geosite:t3code`. Если сохранил файл под именем `resetand-geosite.dat`, используй `ext:resetand-geosite.dat:t3code`.

В каталоге `sing-box/` есть четыре вида файлов.

| Пример | Что входит |
|---|---|
| `geosite-openai.srs` | Все доменные правила категории с локальными дополнениями |
| `geosite-openai@ads.srs` | Правила категории с атрибутом `ads` |
| `geoip-google.srs` | IP-подсети |
| `geo-google.srs` | Домены или IP для совпадающих имён GeoSite и GeoIP |

## Изменить правила

Имя файла без расширения задаёт имя категории. Пиши его в нижнем регистре.

- [rules/define](rules/define) создаёт категории. Если имя уже есть в исходном DAT, сборка остановится.
- [rules/extend](rules/extend) дополняет категории из DAT. Если категория исчезла, сборка остановится.

В [rules/extend/openai](rules/extend/openai) достаточно перечислить дополнительные домены. Например, `domain:example.org` включает сам домен и его поддомены. В [rules/define/t3code](rules/define/t3code) можно сочетать несколько типов правил.

Используется подмножество [синтаксиса V2Fly](https://github.com/v2fly/domain-list-community#structure-of-domains).

```text
# Домен и его поддомены
domain:example.org

# Только конкретное имя
full:api.example.net

# Категория целиком, включая все локальные дополнения
include:openai
```

Также поддерживаются домен без префикса, `keyword:` и `regexp:`. Порядок файлов не влияет на разрешение ссылок. Неизвестная категория в `include:` и циклическая ссылка останавливают сборку. Атрибуты из исходного DAT сохраняются. Фильтры вида `include:openai @ads` в локальных правилах пока не поддерживаются.

## Собрать локально

Версия Go указана в [go.mod](go.mod). Для загрузки исходников нужны Make и curl.

```sh
make test
make fetch
make build
```

Команда `make fetch` загружает файлы в `inputs/`. Для повторной сборки с теми же данными запусти только `make build`. После загрузки зависимостей Go сборщику сеть не требуется.

Пути можно указать явно.

```sh
go run . --geosite inputs/geosite.dat --geoip inputs/geoip.dat --rules rules --output dist
```

## Публикация

[GitHub Actions](https://github.com/Resetand/geofiles/actions/workflows/build.yml) запускает сборку дважды в сутки, при обновлении `main` и вручную. GitHub Pages раздаёт отдельные файлы. При изменении содержимого сборки в [Releases](https://github.com/Resetand/geofiles/releases) появляется новая версия с архивом `geofiles.tar.gz` и контрольными суммами в `manifest.json`.

Для локального отката скачай архив нужного релиза и распакуй в пустой каталог. Замени DAT на узле или подключи нужный SRS как локальный файл в sing-box. Подписка на Pages всегда получает последнюю опубликованную сборку.

## Переход с ветки build

[Ветка build](https://github.com/Resetand/geofiles/tree/build) заморожена. Старые ссылки продолжают работать, но обновлений по ним больше нет. Чтобы получать новые версии, замени префикс `https://raw.githubusercontent.com/Resetand/geofiles/build/` или `https://github.com/Resetand/geofiles/raw/refs/heads/build/` на `https://resetand.github.io/geofiles/`. Путь к файлу оставь прежним.

Локальные правила теперь входят и в `geosite.dat`. Проверь маршруты Xray, которые используют расширяемые категории. В SRS корневое имя из одного компонента теперь совпадает и само с собой, и с поддоменами, как в Xray.

Проект основан на [runetfreedom/russia-v2ray-rules-dat](https://github.com/runetfreedom/russia-v2ray-rules-dat).
