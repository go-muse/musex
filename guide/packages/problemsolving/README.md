# Направления и классы композиторских задач

☑ — решение доступно в пределах выбранных правил и контрактов; ☐ — задача пока не реализована. Отметки редактируются в Markdown. Каждый полный пример содержит входные данные, настройки и ожидаемый вывод.

Запуск из корня репозитория: `GOWORK=off go run -mod=readonly ./examples/problemsolving/<имя-примера>`. Проверить все примеры и таблицу: `make problem-solving-examples`.

| Направление | Подраздел — класс задач | Задачи композитора |
| --- | --- | --- |
| Ладовая организация | **Выбор ладовых вариантов и сопоставление прочтений** — [`scalechoice`](modal/scalechoice.md) | ☑ Какие лады из выбранного каталога совместимы с моими нотами?<br>[Полный пример](../../../examples/problemsolving/compatible-modes/main.go) |
|  |  | ☑ Какая ещё не сыгранная нота исключит часть найденных составов?<br>[Полный пример](../../../examples/problemsolving/distinguishing-note/main.go) |
|  |  | ☑ Как меняются ступени при выборе другого центра того же состава?<br>[Полный пример](../../../examples/problemsolving/degrees-by-center/main.go) |
|  |  | ☑ Какие лады совместимы с нотами каждого участка партитуры?<br>[Полный пример](../../../examples/problemsolving/score-sections/main.go) |
|  |  | ☐ Какие признаки поддерживают возможный ладовый центр? |
|  | **Сравнение одной пробной правки** — [`scalechoice`](modal/scalechoice.md) | ☑ Как изменится состав нот при замене одной ноты?<br>[Полный пример](../../../examples/problemsolving/replacement-tones/main.go) |
|  |  | ☑ Какие ладовые прочтения сохранятся, появятся или исчезнут?<br>[Полный пример](../../../examples/problemsolving/replacement-readings/main.go) |
|  |  | ☑ Как изменятся соседние мелодические ходы?<br>[Полный пример](../../../examples/problemsolving/replacement-neighbors/main.go) |
|  |  | ☑ Чем замена одного вхождения отличается от замены всех нот с тем же написанием?<br>[Полный пример](../../../examples/problemsolving/one-versus-all/main.go) |
|  |  | ☑ Какие замечания голосоведения добавит или устранит правка выбранной ноты?<br>[Полный пример](../../../examples/problemsolving/score-finding-diff/main.go)<br>[Голосоведение](polyphony/voiceleading.md) |
|  | **Тяготения и разрешения по выбранным правилам** — [`tendency`](modal/tendency.md) | ☑ Куда может двигаться ступень по выбранному правилу?<br>[Полный пример](../../../examples/problemsolving/degree-targets/main.go) |
|  |  | ☑ Чем обосновано каждое направление тяготения?<br>[Полный пример](../../../examples/problemsolving/tendency-basis/main.go) |
|  |  | ☑ Как разрешить два голоса совместно?<br>[Полный пример](../../../examples/problemsolving/two-voice-resolution/main.go) |
|  |  | ☑ Чем различаются разрешения по выбранным схемам?<br>[Полный пример](../../../examples/problemsolving/resolution-schemes/main.go) |
|  |  | ☐ Выполнено ли выбранное правило разрешения в движении голосов партитуры? |
| Полифония | **Проверка движения голосов и расположения созвучий** — [`voiceleading`](polyphony/voiceleading.md) | ☑ Где голоса движутся параллельными квинтами?<br>[Полный пример](../../../examples/problemsolving/parallel-fifths/main.go) |
|  |  | ☑ Где голоса движутся параллельными октавами?<br>[Полный пример](../../../examples/problemsolving/parallel-octaves/main.go) |
|  |  | ☑ Где голоса перекрещиваются?<br>[Полный пример](../../../examples/problemsolving/voice-crossings/main.go) |
|  |  | ☑ Где голоса перекрывают друг друга?<br>[Полный пример](../../../examples/problemsolving/voice-overlaps/main.go) |
|  |  | ☑ Какова величина каждого скачка?<br>[Полный пример](../../../examples/problemsolving/melodic-leaps/main.go) |
|  |  | ☑ Соблюдено ли выбранное правило компенсации скачка?<br>[Полный пример](../../../examples/problemsolving/leap-recovery/main.go) |
|  |  | ☑ Какие звуки удвоены?<br>[Полный пример](../../../examples/problemsolving/doubled-tones/main.go) |
|  |  | ☑ Каких звуков из заданного состава не хватает?<br>[Полный пример](../../../examples/problemsolving/missing-tones/main.go) |
|  |  | ☑ Соблюдены ли выбранные расстояния между голосами?<br>[Полный пример](../../../examples/problemsolving/voice-distances/main.go) |
|  |  | ☑ Каким нотам исходной партитуры соответствует каждая находка?<br>[Полный пример](../../../examples/problemsolving/score-findings/main.go) |
|  |  | ☑ Чем заменить выбранную ноту, чтобы устранить указанную находку и не создать новых по выбранным проверкам?<br>[Полный пример](../../../examples/problemsolving/single-note-repairs/main.go) |
|  | **Подбор соединения с заданным следующим аккордом** — [`voiceleading`](polyphony/voiceleading.md) | ☑ Как соединить текущее расположение с заданным составом и басом следующего аккорда?<br>[Полный пример](../../../examples/problemsolving/chord-connections/main.go) |
|  |  | ☑ Какие варианты удовлетворяют выбранным ограничениям?<br>[Полный пример](../../../examples/problemsolving/connection-constraints/main.go) |
|  |  | ☑ Какова сумма перемещений голосов в каждом варианте?<br>[Полный пример](../../../examples/problemsolving/connection-movement/main.go) |
|  |  | ☑ Как дополнить голоса, сохранив закреплённые ноты?<br>[Полный пример](../../../examples/problemsolving/fill-voices/main.go) |
|  |  | ☑ Как подобрать ноты заданного аккорда по диапазонам голосов?<br>[Полный пример](../../../examples/problemsolving/fill-voices-in-ranges/main.go) |
|  |  | ☐ Как найти цепочку соединений, сохранив закреплённые ноты? |
|  |  | ☑ Как найти все цепочки из заданных слоёв созвучий?<br>[Полный пример](../../../examples/problemsolving/chord-chains/main.go) |
|  |  | ☑ Как получить минимум суммарного движения голосов по готовым слоям созвучий?<br>[Полный пример](../../../examples/problemsolving/minimum-movement/main.go) |
|  | **Сравнение готовых гармонизаций** — [`voiceleading`](polyphony/voiceleading.md) | ☑ Чем отличаются несколько гармонизаций одного фрагмента?<br>[Полный пример](../../../examples/problemsolving/compare-harmonizations/main.go)<br>[Пояснение](../../../examples/problemsolving/compare-harmonizations/README.md) |
| Анализ созвучий | **Строение созвучия и флуктуация по Хиндемиту** — [`hindemith`](sonority/hindemith.md) | ☑ Каков основной тон интервала по Хиндемиту?<br>[Полный пример](../../../examples/problemsolving/hindemith-root/main.go) |
|  |  | ☑ К какой группе и подгруппе относится созвучие?<br>[Полный пример](../../../examples/problemsolving/hindemith-group/main.go) |
|  |  | ☑ Где в последовательности растёт или спадает напряжение по этой классификации?<br>[Полный пример](../../../examples/problemsolving/hindemith-fluctuation/main.go) |
|  |  | ☐ Чем отличаются контуры напряжения всех вертикалей и опорных гармоний? |
|  | **Числовое сравнение созвучий по профилю** — [`sonance`](sonority/sonance.md) | ☑ Каковы оценки двух созвучий при одинаковых весах интервалов?<br>[Полный пример](../../../examples/problemsolving/sonance-scores/main.go) |
|  |  | ☑ Вклады каких интервалов дали разницу в оценках?<br>[Полный пример](../../../examples/problemsolving/sonance-contributions/main.go) |
|  |  | ☑ Как удвоение звука изменило оценку?<br>[Полный пример](../../../examples/problemsolving/sonance-doubling/main.go) |
|  |  | ☑ В каких местах партитуры меняется оценка созвучия?<br>[Полный пример](../../../examples/problemsolving/sonance-timeline/main.go) |
|  |  | ☐ Каковы оценки автоматически найденных гармонизаций? |
