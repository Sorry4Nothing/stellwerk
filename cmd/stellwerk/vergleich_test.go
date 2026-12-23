package main

import (
	"reflect"
	"testing"
)

func TestIdsUndErwartetLesen(t *testing.T) {
	ids, err := idsLesen(" 1, 5,16 ")
	if err != nil || !reflect.DeepEqual(ids, []int64{1, 5, 16}) {
		t.Fatalf("ids = %v, %v", ids, err)
	}
	soll, err := erwartetLesen("1=91, 5=80", ids)
	if err != nil || !reflect.DeepEqual(soll, map[int64]int{1: 91, 5: 80}) {
		t.Fatalf("erwartet = %v, %v", soll, err)
	}
	for _, s := range []string{"", "x", "0", "-3"} {
		if _, err := idsLesen(s); err == nil {
			t.Errorf("-stellen %q hätte scheitern müssen", s)
		}
	}
	for _, s := range []string{"1", "1=101", "1=x", "2=50"} {
		if _, err := erwartetLesen(s, []int64{1}); err == nil {
			t.Errorf("-erwartet %q hätte scheitern müssen", s)
		}
	}
}
