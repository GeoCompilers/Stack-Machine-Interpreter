# Интерпретатор и компилятор L0

Реализация на Go с двумя путями исполнения JSON AST:

- `internal/interpreter` — новая версия языка: объявления `var`, локальные области,
  функции как значения, вызовы и `return`.
- `internal/compiler` → `internal/stackmachine` — компиляция в инструкции и их
  выполнение; поддержка объявлений и функций здесь ещё предстоит.
- `internal/runtime` — общие значения, операции, образцы, ввод и вывод.

Оба пути поддерживают числа, изменяемые строки, массивы, S-expressions, списки
и `switch`. Исходный текст разбирает внешний [референс](https://dboulytchev.github.io/eval.html).

## Запуск

Нужны Go версии из `go.mod` и Node.js. Для первой загрузки веб-парсера нужен `curl`;
закреплённая версия проверяется по SHA-256 и сохраняется в локальный кеш.

Пример `program.l0` для нового интерпретатора:

```text
{
  var n;
  fun twice(x) { return x * 2; }
  read(n);
  write(twice(n));
  write("done");
}
```

При вводе `3` результат — `6, "done"`. Переменные нужно объявлять; свободные имена
функций ищутся в окружении вызова. `return` немедленно выходит из функции, в том
числе из вложенного цикла или `switch` — это намеренное исправление поведения сайта.
Без `return` или при `return;` результат равен `0`.

```sh
make run SOURCE=program.l0 INPUT=input.txt
make ast SOURCE=program.l0 AST=program.ast.json
make run AST=program.ast.json INPUT=input.txt
```

Компилятор пока не поддерживает `scope`, функции и `return`. Команды
`make compile SOURCE=program.l0 FORMAT=text` и `make run-sm SOURCE=program.l0 INPUT=input.txt`
могут завершаться ошибкой на новых узлах AST. Runtime уже использует новые общие правила;
совместимость со старыми ожиданиями компилятора и SM временно не поддерживается.

`compile` и `run-sm` также принимают `AST=...`. `OUTPUT=result.txt` сохраняет
результат исполнения; `CODE=code.json` — результат компиляции. Ввод — значения
через запятую; без `read` передавай пустой файл.

Все команды используют один веб-парсер с функциями. `REFERENCE_JS=/path/to/L0.js`
явно выбирает свой файл. `REFERENCE=docker` оставляет прежний Docker-парсер
без новых возможностей.

Проверки интерпретатора: `go test ./internal/runtime ./internal/interpreter ./cmd/interpreter`.
Также доступны `make test-workflow` и `make test-reference`.
Полный `make test` пока содержит старые ожидания компилятора и SM и может падать.
Последняя проверяет исторические корпуса SM и новый корпус интерпретатора;
известные отличия от сайта записаны отдельно от наблюдений референса.
Сборка без Node.js: `make build-interpreter build-compiler build`. Команды: `make help`.
