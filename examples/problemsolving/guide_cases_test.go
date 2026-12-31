package problemsolving_test

// These expected questions and answers define the public tutorial contract.
// They do not depend on the presence or contents of example source files.
var guideCases = []struct {
	direction, group, classPath, question, slug string
	result                                      []string
}{
	{"Ладовая организация", "Выбор ладовых вариантов и сопоставление прочтений — scalechoice", "modal/scalechoice.md", "Какие лады из выбранного каталога совместимы с моими нотами?", "compatible-modes", []string{"C ionian", "C lydian", "C mixolydian"}},
	{"Ладовая организация", "Выбор ладовых вариантов и сопоставление прочтений — scalechoice", "modal/scalechoice.md", "Какая ещё не сыгранная нота исключит часть найденных составов?", "distinguishing-note", []string{"F#: kept C lydian; dropped C ionian, C mixolydian"}},
	{"Ладовая организация", "Выбор ладовых вариантов и сопоставление прочтений — scalechoice", "modal/scalechoice.md", "Как меняются ступени при выборе другого центра того же состава?", "degrees-by-center", []string{"C ionian: F=4", "D dorian: F=3"}},
	{"Ладовая организация", "Выбор ладовых вариантов и сопоставление прочтений — scalechoice", "modal/scalechoice.md", "Какие лады совместимы с нотами каждого участка партитуры?", "score-sections", []string{"[3/4,1): C4 [0,1) p1/v1/1/0/0,p1/v1/1/1/0; C aeolian, C dorian, C ionian, C locrian, C lydian, C mixolydian, C phrygian", "[1,3/2): D4 [1,3/2) p1/v1/1/2/0; C aeolian, C dorian, C ionian, C lydian, C mixolydian"}},
	{"Ладовая организация", "Выбор ладовых вариантов и сопоставление прочтений — scalechoice", "modal/scalechoice.md", "Какие признаки поддерживают возможный ладовый центр?", "", nil},
	{"Ладовая организация", "Сравнение одной пробной правки — scalechoice", "modal/scalechoice.md", "Как изменится состав нот при замене одной ноты?", "replacement-tones", []string{"kept=A,B,C,D,E,G; removed=F; added=F#"}},
	{"Ладовая организация", "Сравнение одной пробной правки — scalechoice", "modal/scalechoice.md", "Какие ладовые прочтения сохранятся, появятся или исчезнут?", "replacement-readings", []string{"kept=none; removed=C ionian; added=C lydian"}},
	{"Ладовая организация", "Сравнение одной пробной правки — scalechoice", "modal/scalechoice.md", "Как изменятся соседние мелодические ходы?", "replacement-neighbors", []string{"2->3: m2/1 -> M2/2", "3->4: M2/2 -> m2/1"}},
	{"Ладовая организация", "Сравнение одной пробной правки — scalechoice", "modal/scalechoice.md", "Чем замена одного вхождения отличается от замены всех нот с тем же написанием?", "one-versus-all", []string{"one: matched=3; changed=3; notes=C4,D4,E4,F#4,G4,A4,B4,F4; readings=none", "all: matched=3,7; changed=3,7; notes=C4,D4,E4,F#4,G4,A4,B4,F#4; readings=C lydian"}},
	{"Ладовая организация", "Сравнение одной пробной правки — scalechoice", "modal/scalechoice.md", "Какие замечания голосоведения добавит или устранит правка выбранной ноты?", "", nil},
	{"Ладовая организация", "Тяготения и разрешения по выбранным правилам — tendency", "modal/tendency.md", "Куда может двигаться ступень по выбранному правилу?", "degree-targets", []string{"I(0): preferred=false", "III(0): preferred=true"}},
	{"Ладовая организация", "Тяготения и разрешения по выбранным правилам — tendency", "modal/tendency.md", "Чем обосновано каждое направление тяготения?", "tendency-basis", []string{"user/next-degree: II -> III upward; basis=next-degree; Move to the next degree in this example."}},
	{"Ладовая организация", "Тяготения и разрешения по выбранным правилам — tendency", "modal/tendency.md", "Как разрешить два голоса совместно?", "two-voice-resolution", []string{"AMIntervalResolution: lower -M2; upper P1; result m3"}},
	{"Ладовая организация", "Тяготения и разрешения по выбранным правилам — tendency", "modal/tendency.md", "Чем различаются разрешения по выбранным схемам?", "resolution-schemes", []string{"SeredaTonal: VII -> VI(0)", "SeredaModal: VII -> I(+1)"}},
	{"Ладовая организация", "Тяготения и разрешения по выбранным правилам — tendency", "modal/tendency.md", "Выполнено ли выбранное правило разрешения в движении голосов партитуры?", "", nil},
	{"Полифония", "Проверка движения голосов и расположения созвучий — voiceleading", "polyphony/voiceleading.md", "Где голоса движутся параллельными квинтами?", "parallel-fifths", []string{"pair=0,1; transition=0->1/4; P5->P5"}},
	{"Полифония", "Проверка движения голосов и расположения созвучий — voiceleading", "polyphony/voiceleading.md", "Где голоса движутся параллельными октавами?", "parallel-octaves", []string{"pair=0,1; transition=0->1/4; P8->P8"}},
	{"Полифония", "Проверка движения голосов и расположения созвучий — voiceleading", "polyphony/voiceleading.md", "Где голоса перекрещиваются?", "voice-crossings", []string{"pair=0,1; span=[1/4,1/2); lower=D4; upper=C4"}},
	{"Полифония", "Проверка движения голосов и расположения созвучий — voiceleading", "polyphony/voiceleading.md", "Где голоса перекрывают друг друга?", "voice-overlaps", []string{"pair=0,1; transition=0->1/4; next lower A4 above previous upper G4"}},
	{"Полифония", "Проверка движения голосов и расположения созвучий — voiceleading", "polyphony/voiceleading.md", "Какова величина каждого скачка?", "melodic-leaps", []string{"0: M3; chromatic=4; leap=true", "1: m3; chromatic=3; leap=true", "2: P4; chromatic=5; leap=true", "3: -m2; chromatic=-1; leap=false"}},
	{"Полифония", "Проверка движения голосов и расположения созвучий — voiceleading", "polyphony/voiceleading.md", "Соблюдено ли выбранное правило компенсации скачка?", "leap-recovery", []string{"omt-leap-recovery: move=0; reason=no-step-back"}},
	{"Полифония", "Проверка движения голосов и расположения созвучий — voiceleading", "polyphony/voiceleading.md", "Какие звуки удвоены?", "doubled-tones", []string{"C: voices=0,1,3; kind=octave; bass-doubled=true"}},
	{"Полифония", "Проверка движения голосов и расположения созвучий — voiceleading", "polyphony/voiceleading.md", "Каких звуков из заданного состава не хватает?", "missing-tones", []string{"missing=G; extra=none; complete=false"}},
	{"Полифония", "Проверка движения голосов и расположения созвучий — voiceleading", "polyphony/voiceleading.md", "Соблюдены ли выбранные расстояния между голосами?", "voice-distances", []string{"DistanceOMTSATB: applicable=true; pair=2,3; M10 exceeds P8"}},
	{"Полифония", "Проверка движения голосов и расположения созвучий — voiceleading", "polyphony/voiceleading.md", "Каким нотам исходной партитуры соответствует каждая находка?", "score-findings", []string{"P5 at 0: C4 p1/v1/1/0/0,p1/v1/1/1/0 + G4 p2/v1/1/0/0", "P5 at 1/2: D4 p1/v1/1/2/0 + A4 p2/v1/1/1/0"}},
	{"Полифония", "Подбор соединения с заданным следующим аккордом — voiceleading", "polyphony/voiceleading.md", "Как соединить текущее расположение с заданным составом и басом следующего аккорда?", "chord-connections", []string{"F3 C4", "F3 C3"}},
	{"Полифония", "Подбор соединения с заданным следующим аккордом — voiceleading", "polyphony/voiceleading.md", "Какие варианты удовлетворяют выбранным ограничениям?", "connection-constraints", []string{"complete: F3 C4; F3 C3", "complete+no-crossings: F3 C4"}},
	{"Полифония", "Подбор соединения с заданным следующим аккордом — voiceleading", "polyphony/voiceleading.md", "Какова сумма перемещений голосов в каждом варианте?", "connection-movement", []string{"F3 C4: moves=+5,+5; total=10", "F3 C3: moves=+5,-7; total=12"}},
	{"Полифония", "Подбор соединения с заданным следующим аккордом — voiceleading", "polyphony/voiceleading.md", "Как дополнить голоса, сохранив закреплённые ноты?", "", nil},
	{"Полифония", "Подбор соединения с заданным следующим аккордом — voiceleading", "polyphony/voiceleading.md", "Как найти цепочку соединений, сохранив закреплённые ноты?", "", nil},
	{"Полифония", "Подбор соединения с заданным следующим аккордом — voiceleading", "polyphony/voiceleading.md", "Как найти все цепочки из заданных слоёв созвучий?", "chord-chains", []string{"indices=[1 0 0] sonorities=4 connections=3 totals=[9 3 4]", "empty=0", "start-only: chains=1 sonorities=1 connections=0 indices=[]"}},
	{"Анализ созвучий", "Строение созвучия и флуктуация по Хиндемиту — hindemith", "sonority/hindemith.md", "Каков основной тон интервала по Хиндемиту?", "hindemith-root", []string{"perfect fifth: series=3; root=C4"}},
	{"Анализ созвучий", "Строение созвучия и флуктуация по Хиндемиту — hindemith", "sonority/hindemith.md", "К какой группе и подгруппе относится созвучие?", "hindemith-group", []string{"group=I; subgroup=1; bass=C4; root=C4"}},
	{"Анализ созвучий", "Строение созвучия и флуктуация по Хиндемиту — hindemith", "sonority/hindemith.md", "Где в последовательности растёт или спадает напряжение по этой классификации?", "hindemith-fluctuation", []string{"0->1: rise; delta=+1", "1->2: fall; delta=-1"}},
	{"Анализ созвучий", "Строение созвучия и флуктуация по Хиндемиту — hindemith", "sonority/hindemith.md", "Чем отличаются контуры напряжения всех вертикалей и опорных гармоний?", "", nil},
	{"Анализ созвучий", "Числовое сравнение созвучий по профилю — sonance", "sonority/sonance.md", "Каковы оценки двух созвучий при одинаковых весах интервалов?", "sonance-scores", []string{"fourth=1; fifth=2"}},
	{"Анализ созвучий", "Числовое сравнение созвучий по профилю — sonance", "sonority/sonance.md", "Вклады каких интервалов дали разницу в оценках?", "sonance-contributions", []string{"fourth: interval=5; count=1; weight=1; value=1", "fifth: interval=7; count=1; weight=2; value=2", "difference=1"}},
	{"Анализ созвучий", "Числовое сравнение созвучий по профилю — sonance", "sonority/sonance.md", "Как удвоение звука изменило оценку?", "sonance-doubling", []string{"note-pairs: original=2; doubled=3", "pitch-class-set: original=1; doubled=1"}},
	{"Анализ созвучий", "Числовое сравнение созвучий по профилю — sonance", "sonority/sonance.md", "В каких местах партитуры меняется оценка созвучия?", "sonance-timeline", []string{
		"[0,1/2): score=10; C4 [0,1) p1/v1/1/0/0,p1/v1/1/1/0; G4 [0,1/2) p2/v1/1/0/0",
		"[1/2,1): score=-3; C4 [0,1) p1/v1/1/0/0,p1/v1/1/1/0; F4 [1/2,1) p2/v1/1/1/0",
		"change at 1/2: before=10; after=-3; delta=-13",
		"change at 1: before=-3; after=0; delta=3",
	}},
	{"Анализ созвучий", "Числовое сравнение созвучий по профилю — sonance", "sonority/sonance.md", "Каковы оценки автоматически найденных гармонизаций?", "", nil},
}
