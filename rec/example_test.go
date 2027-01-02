package rec_test

import (
	"fmt"
	"strings"
	"time"

	"repani.com/rec"
	"repani.com/row"
)

// shop is the Go that the reference shows, compiled and run here;
// TestSpecExamples holds the two to be one text.
func shop(shopRec string, b []byte) error {
	schema, err := rec.Parse(rec.File{Name: "shop.rec", Text: shopRec})
	if err != nil {
		return err
	}
	records, err := schema.Data(rec.File{Name: "shop.data", Text: string(b)})
	if err != nil {
		return err // a line for each fault: shop.data:7: ...
	}
	for _, r := range records { // in the file's order
		f := r.Rec.Fields
		switch r.Rec.Type {
		case "shop":
			if phone, ok := f["phone"].(string); ok { // none is nil
				fmt.Println(phone)
			}
			fmt.Println(time.Duration(f["opens"].(row.TimeOfDay)) * time.Millisecond)
			for _, v := range f["shut"].([]any) {
				fmt.Println(time.Unix(int64(v.(row.Day))*86400, 0).UTC())
			}
		case "item": // r.Key is "item/lamp-2"
			id, price := f["id"].(string), f["price"].(row.Decimal)
			fmt.Println(id, price, price.Mantissa, price.Scale) // lamp-2 24.90 2490 2
		}
	}
	return nil
}

// Example reads the reference's own shop.data by its shop.rec.
func Example() {
	shown := func(from, to string) string {
		_, s, _ := strings.Cut(rec.Spec(), from)
		s, _, _ = strings.Cut(s, to)
		return strings.ReplaceAll(s, "\n\t", "\n")
	}
	err := shop(shown("\nshop.rec:\n", "\nshop.data:\n"), []byte(shown("\nshop.data:\n", "\n\"rec check")))
	fmt.Println(err)
	// Output:
	// 8h30m0s
	// 2027-01-01 00:00:00 +0000 UTC
	// 2027-12-25 00:00:00 +0000 UTC
	// lamp-2 24.90 2490 2
	// <nil>
}
