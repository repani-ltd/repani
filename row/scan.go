package row

import "time"

// Scan puts a row's items in variables, one each. Each dst points to a
// variable of the type Decode gives its item (ROW.t section 8), to a
// pointer to that type, which none makes nil, or to an any, which takes
// whatever is there:
//
//	var name string
//	var paid *row.Decimal // may be none
//	var sharers row.Row
//	err := row.Scan(r, &name, &paid, &sharers)
//
// r is a Row, a []any, or an item that should be a row, so the rows in a
// row are scanned as they come. An item of another type is S001, a row
// that ends before the variables do S002, items left after the last one
// S003, each at the item's position in r. The variables before the item
// at fault are set by then.
func Scan(r any, dst ...any) error {
	v, err := norm(r)
	if err != nil {
		return err
	}
	items, ok := v.(Row)
	if !ok {
		return fail("S001", "%s where row was asked for", TypeName(v))
	}
	for i := range max(len(items), len(dst)) {
		switch {
		case i == len(items):
			err = fail("S002", "the row ends where %T was to be filled", dst[i])
		case i == len(dst):
			err = fail("S003", "%d items left", len(items)-i)
		default:
			if v, err = norm(items[i]); err == nil {
				err = put(dst[i], v)
			}
		}
		if err != nil {
			err.Path = []int{i}
			return err
		}
	}
	return nil
}

// put puts a normalised value in what dst points to.
func put(dst, v any) *Error {
	switch p := dst.(type) {
	case *any:
		*p = v
		return nil
	case *bool, **bool:
		return set[bool](dst, v)
	case *int64, **int64:
		return set[int64](dst, v)
	case *Decimal, **Decimal:
		return set[Decimal](dst, v)
	case *float64, **float64:
		return set[float64](dst, v)
	case *Day, **Day:
		return set[Day](dst, v)
	case *time.Time, **time.Time:
		return set[time.Time](dst, v)
	case *TimeOfDay, **TimeOfDay:
		return set[TimeOfDay](dst, v)
	case *Duration, **Duration:
		return set[Duration](dst, v)
	case *string, **string:
		return set[string](dst, v)
	case *[]byte, **[]byte:
		return set[[]byte](dst, v)
	case *Row, **Row:
		return set[Row](dst, v)
	}
	return fail("V009", "%T points to no type an item has", dst)
}

// set puts v in dst, a *T, or a **T, which none makes nil.
func set[T any](dst, v any) *Error {
	x, ok := v.(T)
	switch p := dst.(type) {
	case *T:
		if ok {
			*p = x
			return nil
		}
	case **T:
		if *p = nil; ok {
			some := x // allocated for this case alone
			*p = &some
		}
		if ok || v == nil {
			return nil
		}
	}
	return fail("S001", "%s where %s was asked for", TypeName(v), TypeName(x))
}
