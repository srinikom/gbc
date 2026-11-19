package units

// Scale is a Copy value shared by the shapes package.
type Scale struct{ Num, Den int }

func (s Scale) Apply(x int) int { return x * s.Num / s.Den }
