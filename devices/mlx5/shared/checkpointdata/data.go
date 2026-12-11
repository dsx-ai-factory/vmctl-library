// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT

// Package checkpointdata owns detached checkpoint values. Capture accepts only
// explicitly selected data structures, never live device models. Reflection is
// used to enforce that boundary and copy data, not to select persistent fields.
package checkpointdata

import (
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"sync"
	"time"
)

// Value has no reference to its source. Its contents cannot be mutated by the
// caller or inspected as a live object; encoding needs no device locks or I/O.
type Value struct{ data any }

var types sync.Map
var clockType = reflect.TypeFor[time.Time]()
var rawType = reflect.TypeFor[json.RawMessage]()
var jsonHook = reflect.TypeFor[json.Marshaler]()
var textHook = reflect.TypeFor[encoding.TextMarshaler]()

// CheckType rejects execution capabilities even in nil fields and empty slices.
// A new field therefore cannot silently become a checkpoint runtime dependency.
func CheckType(t reflect.Type) error {
	if t == nil {
		return fmt.Errorf("checkpoint data has no type")
	}
	if cached, ok := types.Load(t); ok {
		if cached == true {
			return nil
		}
		return cached.(error)
	}
	err := checkType(t, map[reflect.Type]bool{})
	if err != nil {
		types.Store(t, err)
	} else {
		types.Store(t, true)
	}
	return err
}

func checkType(t reflect.Type, visiting map[reflect.Type]bool) error {
	if t == clockType || t == rawType {
		return nil
	}
	if t.Implements(jsonHook) || t.Implements(textHook) || t.Kind() != reflect.Pointer && (reflect.PointerTo(t).Implements(jsonHook) || reflect.PointerTo(t).Implements(textHook)) {
		return fmt.Errorf("checkpoint data %s has an executable encoding hook", t)
	}
	if visiting[t] {
		return nil // Recursive data types are allowed; value depth is bounded below.
	}
	visiting[t] = true
	defer delete(visiting, t)
	switch t.Kind() {
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64, reflect.String:
		return nil
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return checkType(t.Elem(), visiting)
	case reflect.Map:
		if err := checkType(t.Key(), visiting); err != nil {
			return err
		}
		return checkType(t.Elem(), visiting)
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				return fmt.Errorf("checkpoint data %s.%s is private runtime state", t, f.Name)
			}
			if err := checkType(f.Type, visiting); err != nil {
				return fmt.Errorf("checkpoint data %s.%s: %w", t, f.Name, err)
			}
		}
		return nil
	default:
		return fmt.Errorf("checkpoint data cannot contain %s", t)
	}
}

// Capture copies a reviewed data structure, including all pointed-to data. No
// encoding hooks or methods on the supplied object are called during capture.
func Capture(data any) (Value, error) {
	if err := CheckType(reflect.TypeOf(data)); err != nil {
		return Value{}, err
	}
	owned, err := clone(reflect.ValueOf(data), 0)
	if err != nil {
		return Value{}, err
	}
	return Value{owned.Interface()}, nil
}

func clone(v reflect.Value, depth int) (reflect.Value, error) {
	if depth > 128 {
		return reflect.Value{}, fmt.Errorf("checkpoint data is cyclic or exceeds 128 levels")
	}
	if v.Type() == clockType {
		return reflect.ValueOf(v.Interface().(time.Time).Round(0).UTC()), nil
	}
	r := reflect.New(v.Type()).Elem()
	copyInto := func(dst, src reflect.Value) error {
		owned, err := clone(src, depth+1)
		if err != nil {
			return err
		}
		dst.Set(owned)
		return nil
	}
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			r.Set(reflect.New(v.Type().Elem()))
			if err := copyInto(r.Elem(), v.Elem()); err != nil {
				return r, err
			}
		}
	case reflect.Slice:
		if !v.IsNil() {
			r.Set(reflect.MakeSlice(v.Type(), v.Len(), v.Len()))
			if v.Type().Elem().Kind() == reflect.Uint8 {
				reflect.Copy(r, v)
				return r, nil
			}
			for i := 0; i < v.Len(); i++ {
				if err := copyInto(r.Index(i), v.Index(i)); err != nil {
					return r, err
				}
			}
		}
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if err := copyInto(r.Index(i), v.Index(i)); err != nil {
				return r, err
			}
		}
	case reflect.Map:
		if !v.IsNil() {
			r.Set(reflect.MakeMapWithSize(v.Type(), v.Len()))
			it := v.MapRange()
			for it.Next() {
				key, err := clone(it.Key(), depth+1)
				if err != nil {
					return r, err
				}
				value, err := clone(it.Value(), depth+1)
				if err != nil {
					return r, err
				}
				r.SetMapIndex(key, value)
			}
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if err := copyInto(r.Field(i), v.Field(i)); err != nil {
				return r, err
			}
		}
	default:
		r.Set(v)
	}
	return r, nil
}

func (v Value) MarshalJSON() ([]byte, error) { return json.Marshal(v.data) }
