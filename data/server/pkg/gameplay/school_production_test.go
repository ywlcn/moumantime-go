package gameplay

import (
	"math/rand"
	"reflect"
	"testing"
)

func TestSchoolProductionFastQueueMatchesEvents(t *testing.T) {
	rng := rand.New(rand.NewSource(714))
	for trial := 0; trial < 4000; trial++ {
		slots := rng.Intn(6) + 1
		cd := int64(rng.Intn(100) + 1)
		now := int64(rng.Intn(2000) + 100)
		fast := &SchoolStream{Waiting: int64(rng.Intn(150)), Starts: make([]int64, slots)}
		for i := range fast.Starts {
			if rng.Intn(4) != 0 {
				fast.Starts[i] = int64(rng.Intn(100) + 1)
			}
		}
		slow := &SchoolStream{Waiting: fast.Waiting, Starts: append([]int64{}, fast.Starts...)}
		var want int64
		for {
			index := -1
			at := int64(1 << 62)
			for i, s := range slow.Starts {
				if s > 0 && s+cd < at {
					at = s + cd
					index = i
				}
			}
			if index < 0 || at > now {
				break
			}
			want++
			if slow.Waiting > 0 {
				slow.Starts[index] = at
				slow.Waiting--
			} else {
				slow.Starts[index] = 0
			}
		}
		got := schoolAdvanceStream(fast, now, cd)
		if got != want || !reflect.DeepEqual(fast, slow) {
			t.Fatalf("case%d now%d cd%d got%d want%d fast%+v slow%+v", trial, now, cd, got, want, fast, slow)
		}
	}
}

func TestSchoolProductionDistributionConservesActualGraduates(t *testing.T) {
	for _, n := range []int64{0, 1, 6, 103, 1000000000} {
		p, err := schoolWeightedParts(n, []int64{1000000, 2000000, 3000000, 0})
		if err != nil {
			t.Fatal(err)
		}
		var total int64
		for _, v := range p {
			total += v
		}
		if total != n || p[3] != 0 {
			t.Fatal(n, p)
		}
	}
	if _, err := schoolWeightedParts(1, []int64{0, 0}); err == nil {
		t.Fatal("empty weights accepted")
	}
}
