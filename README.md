# Интерпретатор и компилятор L0

Реализация на Go: выполнение JSON AST напрямую или компиляция AST в инструкции
стековой машины с последующим выполнением. Поддерживаются числа, строки, массивы,
S-expressions, списки и `switch` с образцами в обоих путях исполнения.

## Архитектура

- `internal/interpreter` — декодирование и выполнение AST.
- `internal/compiler` — преобразование AST в JSON инструкций SM.
- `internal/stackmachine` — проверка глубины стека и выполнение инструкций SM.
- `internal/runtime` — общие значения, операции, образцы, ввод и вывод.
- `cmd` — CLI этих трёх программ.

Исходный текст разбирает внешний [референс](https://dboulytchev.github.io/eval.html).
Наш интерпретатор и компилятор принимают готовый AST.

## Запуск

Нужен Go версии из `go.mod`. Для `make run`, `make run-sm` и работы с референсом
также нужен Node.js. Все команды выполняются из корня репозитория.

Готовый пример через AST-интерпретатор и через компилятор с SM:

```sh
make run AST=examples/switch.ast.json INPUT=examples/switch.input.txt
make run-sm AST=examples/switch.ast.json INPUT=examples/switch.input.txt
```

Листинг с глубиной стека после каждой команды:

```sh
make compile AST=examples/switch.ast.json FORMAT=text
```

Добавь `OUTPUT=result.txt`, чтобы сохранить результат в файл. Ввод — значения через
запятую; если `read` не используется, передавай пустой файл.

Сборка и прямой запуск без Node.js:

```sh
make build-interpreter build-compiler build
./interpreter.exe -code examples/switch.ast.json -input examples/switch.input.txt
./compiler.exe -code examples/switch.ast.json -output code.json
./main.exe -code code.json -input examples/switch.input.txt
```

Запуск исходника (по умолчанию используется новый веб-парсер):

```sh
make run SOURCE=program.txt INPUT=input.txt
make run-sm SOURCE=program.txt INPUT=input.txt
```

`run` исполняет AST напрямую; `run-sm` компилирует AST нашим компилятором и запускает
SM. Веб-референс только преобразует исходник в AST. Закреплённый `L0.js` загружается
автоматически при первом запуске из исходника (нужен `curl`), затем используется
локальный кеш. Docker можно выбрать явно: `REFERENCE=docker`.

Проверки: `make test` (Go), `make test-workflow` (запуск),
`make test-reference` (сохранённые файлы и актуальный референс). Остальные команды: `make help`.
Техническое описание `switch`: [SWITCH.md](SWITCH.md).
