package main

type File struct{ Name string }

//gbc:drop
func (f *File) Drop() {}

type Wrap struct{ S string }

func fromRef(w *Wrap) string {
	//gbc:move
	return w.S // ERROR move "cannot move out of w.S, which is behind a reference"
}

//gbc:param s=own
func fromIndex(s []string) string {
	//gbc:move
	return s[0] // ERROR move "cannot move out of element s[_]"
}

//gbc:param f=own
func fromDrop(f File) string {
	//gbc:move
	return f.Name // ERROR move "cannot move out of field f.Name: type File implements Drop"
}

func main() {}
