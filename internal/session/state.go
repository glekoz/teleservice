package session

type State int

const (
	StatePending State = iota
	StateAuthorized
	StateDeleted
)

func (s State) String() string {
	switch s {
	case StatePending:
		return "pending"
	case StateAuthorized:
		return "authorized"
	case StateDeleted:
		return "deleted"
	default:
		return "unknown"
	}
}
