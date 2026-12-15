package gameplay

import (
	"fmt"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestFourSeaApprovalRechecksServerEligibility(t *testing.T) {
	for _, cross := range []bool{false, true} {
		t.Run(fmt.Sprint("cross=", cross), func(t *testing.T) {
			const prefix = "fourSea-approval-server"
			e, rules, initial := fourSeaTeamFixture(t, prefix)
			rules.CrossServer = cross
			dir := t.TempDir()
			st, err := storage.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { st.Close() }()
			world, leader, applicant := prefix+"/world", prefix+"/member-1", prefix+"/member-2"
			if _, err := st.TransactionMany(initial, func(rs map[string]*storage.Role) error {
				rs[leader].Set(1052, 77)
				rs[applicant].Set(1052, 77)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			call := func(actor, op string, args gameconfig.Row) (any, error) {
				t.Helper()
				args["activityId"] = int64(866)
				var out any
				_, err := st.TransactionMany(initial, func(rs map[string]*storage.Role) error {
					var er error
					out, _, er = e.FourSeaTeamCommand(rs[world], rs[actor], rs, rules, op, args)
					return er
				})
				return out, err
			}
			out, err := call(leader, "teamCreate", gameconfig.Row{"teamName": "迁服审核", "firstCreateFlg": true})
			if err != nil {
				t.Fatal(err)
			}
			tid := out.(map[string]any)["teamInfo"].(map[string]any)["teamId"].(int64)
			if _, err = call(applicant, "joinTeam", gameconfig.Row{"teamId": tid}); err != nil {
				t.Fatal(err)
			}
			setServer := func(server int64) {
				t.Helper()
				_, err := st.TransactionMany(initial, func(rs map[string]*storage.Role) error {
					rs[applicant].Set(1061, server)
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			setServer(3) // Neither the same union nor cross-server mode grants period eligibility.
			before, _ := st.LoadOrCreate(world, initial[world])
			if _, err = call(leader, "teamApplyAgree", gameconfig.Row{"playerId": int64(2)}); !IsRefusal(err) {
				t.Fatalf("out-of-period server accepted: %v", err)
			}
			st.Close()
			st, err = storage.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			after, _ := st.LoadOrCreate(world, initial[world])
			if !reflect.DeepEqual(before, after) {
				t.Fatal("refused approval changed durable world")
			}
			r, _ := st.LoadOrCreate(applicant, initial[applicant])
			if Get(r, 15125) != 0 || Get(r, Key(13005, 101000)) != 20 {
				t.Fatal("refused approval changed membership or assets")
			}
			setServer(2) // Bound server is valid; same-union or cross-server joining still works.
			if _, err = call(leader, "teamApplyAgree", gameconfig.Row{"playerId": int64(2)}); err != nil {
				t.Fatal(err)
			}
			r, _ = st.LoadOrCreate(applicant, initial[applicant])
			if Get(r, 15125) != tid || Get(r, Key(13005, 101000)) != 20 {
				t.Fatal("valid approval did not commit without asset changes")
			}
		})
	}
}
