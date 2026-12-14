package vless

import (
	"bytes"
	"reflect"
)

// ReadBuffers obtains the pending input for a Vision connection before
// switching to raw reads. TLS implementations keep these two fields private.
// Check the layout before exposing pointers and keep both pointers visible
// to the garbage collector throughout the conversion.
func ReadBuffers(conn any) (*bytes.Reader, *bytes.Buffer, bool) {
	v := reflect.ValueOf(conn)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return nil, nil, false
	}
	t := v.Elem().Type()
	i, iok := t.FieldByName("input")
	r, rok := t.FieldByName("rawInput")
	if !iok || !rok || len(i.Index) != 1 || len(r.Index) != 1 || i.Type != reflect.TypeFor[bytes.Reader]() || r.Type != reflect.TypeFor[bytes.Buffer]() {
		return nil, nil, false
	}
	input := v.Elem().Field(i.Index[0]).Addr()
	raw := v.Elem().Field(r.Index[0]).Addr()
	return (*bytes.Reader)(input.UnsafePointer()), (*bytes.Buffer)(raw.UnsafePointer()), true
}
