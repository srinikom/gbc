package main

type File struct{ Name string }

func (f mut[File]) Drop() {}

type Wrap struct{ S string }

func fromRef(w ref[Wrap]) string {
	return w.S // ERROR move "cannot move out of w.S, which is behind a reference"
}

func fromIndex(s []string) string {
	return s[0] // ERROR move "cannot move out of element s[_]"
}

func fromDrop(f File) string {
	return f.Name // ERROR move "cannot move out of field f.Name: type File implements Drop"
}


func main() {}
