# Замена одной ноты для устранения находки

[Исполняемый код](main.go) полностью создаёт учебное упражнение C4/G4 → D4/A4:
две партии фортепиано, по одному голосу, такт 2/4, две независимые четвертные
атаки от нулевого времени, темп четверть=120. Система Traditional, режим Exact,
Compound=false, Unisons=false, без лиг, поправок и материала произведений.
Нижняя партия — p1/v1, верхняя — p2/v1. Цель берётся из самосравнения 33.9:
квинты пары (0,1) на 0→1/4. Адрес изменения — p2/v1, такт1, событие1, нота0:
конечная A4. Список кандидатов строго A4, B4, B4, C4, E4.

Сначала выбраны квинты, октавы, перекрещивания и перекрытия (`checks=all`), затем
только квинты (`checks=fifths`). Решения — индексы 1,4 и 1,4,3 соответственно.
B4 имеет сдвиг +2, E4 — −5. C4 при всех проверках создаёт перекрещивание
[1/4,1/2) и отсекается. При проверке только квинт оно не входит в разность.
Индекс2 — повтор индекса1, без отдельной пробы. Исходная A4 — отсутствие замены.

Кандидаты выводятся в исходном порядке, решения — по модулю сдвига и индексу.
Это все решения только из заданного списка; художественного выбора и применения
замены к исходнику нет. В общем случае адрес любого звена лиги выбирает полное
звучание: заменяются все его звенья с сохранением собственных Source и cents.

Запуск из корня рабочей копии через одноразовую цель make:

```sh
make -f Makefile -f - single-note-repairs-example <<'MAKE'
single-note-repairs-example:
	go run ./examples/problemsolving/single-note-repairs
MAKE
```

Полный ожидаемый JSON (переносы и отступы добавлены для чтения):

```json
{
  "scenario": "single-note-repairs",
  "result": [
    "input C4/G4 -> D4/A4, quarter-note attacks; target fifths pair=0,1 time=0->1/4; edit=p2/v1/bar1/index1/note0",
    "checks=all index=0 first=0 status=unchanged A4 reasons=[no-change]",
    "checks=all index=1 first=1 status=solution B4 reasons=[] shift=+2 disappeared=1 appeared=0 retained=0",
    "checks=all index=2 first=1 status=duplicate B4 reasons=[]",
    "checks=all index=3 first=3 status=rejected C4 reasons=[new-findings] shift=-9 disappeared=1 appeared=1 retained=0",
    "checks=all index=4 first=4 status=solution E4 reasons=[] shift=-5 disappeared=1 appeared=0 retained=0",
    "checks=all solutions=[1 4]",
    "checks=fifths index=0 first=0 status=unchanged A4 reasons=[no-change]",
    "checks=fifths index=1 first=1 status=solution B4 reasons=[] shift=+2 disappeared=1 appeared=0 retained=0",
    "checks=fifths index=2 first=1 status=duplicate B4 reasons=[]",
    "checks=fifths index=3 first=3 status=solution C4 reasons=[] shift=-9 disappeared=1 appeared=0 retained=0",
    "checks=fifths index=4 first=4 status=solution E4 reasons=[] shift=-5 disappeared=1 appeared=0 retained=0",
    "checks=fifths solutions=[1 4 3]"
  ]
}
```
