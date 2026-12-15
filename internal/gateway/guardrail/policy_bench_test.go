package guardrail

import "testing"

func BenchmarkCompilePolicyCached(b *testing.B) {
	snapshot := maskSnapshot()
	if _, err := CompilePolicy(snapshot, nil); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := CompilePolicy(snapshot, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkNewMasker(b *testing.B) {
	policy, err := CompilePolicy(maskSnapshot(), nil)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if policy.NewMasker() == nil {
			b.Fatal("masker unexpectedly nil")
		}
	}
}
