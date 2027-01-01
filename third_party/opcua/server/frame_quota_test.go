package server

import "testing"

func TestFrameQuota(t *testing.T) {
	for _, n := range []int{529, 530} {
		for _, budget := range []int{1, 100, 1060, 20000} {
			left := budget
			for i := n; i > 0; i-- {
				q := frameQuota(left, i)
				if q < budget/n || q > (budget+n-1)/n || q > left {
					t.Fatalf("budget %d, channels %d, remaining %d, quota %d", budget, n, left, q)
				}
				left -= q
			}
			if left != 0 {
				t.Fatal(left)
			}
		}
	}
}
