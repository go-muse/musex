package track

import (
	"github.com/go-muse/musex/event"
	"github.com/go-muse/musex/voice"
)

// foldValueTies compacts two private, aligned slices. A written tie already
// has a lossless line representation. Only a chain containing a numeric
// length needs a single measured duration. Keep the attack's source and
// the last fermata. Leave unsupported events to voice.FromEvents.
func foldValueTies(es []*event.Event, origins []Entry) ([]*event.Event, []Entry, error) {
	out, places := es[:0], origins[:0]
	for i := 0; i < len(es); {
		end := i
		numeric := es[i].MustDuration().Kind() == event.DurationValue
		for end+1 < len(es) && continuesNoteTie(es[end], es[end+1]) {
			if es[end].MustMarks().Fermata {
				return nil, nil, problem(voice.ErrFermataInTie, origins[end].Place)
			}
			end++
			numeric = numeric || es[end].MustDuration().Kind() == event.DurationValue
		}
		if i == end || !numeric {
			out = append(out, es[i:end+1]...)
			places = append(places, origins[i:end+1]...)
		} else {
			length, err := origins[i].Time.Start.DurationTo(origins[end].Time.End)
			if err != nil {
				return nil, nil, err
			}
			e, err := event.New(es[i].MustContent(), event.MustValueDuration(length.MustFraction()), event.Marks{Fermata: es[end].MustMarks().Fermata})
			if err != nil {
				return nil, nil, err
			}
			out = append(out, e)
			places = append(places, origins[i])
		}
		i = end + 1
	}
	return out, places, nil
}

func continuesNoteTie(current, next *event.Event) bool {
	if current.Kind() != event.KindNote || next.Kind() != event.KindNote {
		return false
	}
	marks := current.MustMarks()
	return len(marks.Ties) > 0 && !marks.Grace && !next.MustMarks().Grace
}
