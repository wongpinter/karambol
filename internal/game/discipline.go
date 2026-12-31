package game

// Discipline is one of the three UMB carom games. They share every rule
// except how many cushions the cue ball must contact before it reaches the
// second object ball.
type Discipline string

const (
	// DisciplineBebas is straight rail / free game: any cannon counts.
	DisciplineBebas Discipline = "bebas"
	// DisciplineSatu is one-cushion: at least one cushion before the second object ball.
	DisciplineSatu Discipline = "satu-bantalan"
	// DisciplineTiga is three-cushion: at least three cushions before the second object ball.
	DisciplineTiga Discipline = "tiga-bantalan"
)

// Disciplines lists the supported games in difficulty order.
var Disciplines = []Discipline{DisciplineBebas, DisciplineSatu, DisciplineTiga}

// ParseDiscipline maps a wire string to a Discipline, defaulting to
// three-cushion for empty input. Unknown values are rejected.
func ParseDiscipline(raw string) (Discipline, bool) {
	switch raw {
	case "":
		return DisciplineTiga, true
	case "bebas", "free":
		return DisciplineBebas, true
	case "satu-bantalan", "satu", "one-cushion":
		return DisciplineSatu, true
	case "tiga-bantalan", "tiga", "three-cushion":
		return DisciplineTiga, true
	default:
		return DisciplineTiga, false
	}
}

// RequiredCushions is the UMB cushion count the cue ball must have made
// before touching the second object ball.
func (d Discipline) RequiredCushions() int {
	switch d {
	case DisciplineBebas:
		return 0
	case DisciplineSatu:
		return 1
	default:
		return 3
	}
}

// Label is the Indonesian display name (the game's primary language).
func (d Discipline) Label() string {
	switch d {
	case DisciplineBebas:
		return "Bebas"
	case DisciplineSatu:
		return "Satu Bantalan"
	default:
		return "Tiga Bantalan"
	}
}
