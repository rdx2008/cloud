package billing

// NormalizeTaxID strips punctuation from a CPF (11 digits) or CNPJ (14 digits) and validates
// its check digits. Sequences of one repeated digit are rejected.
func NormalizeTaxID(s string) (string, bool) {
	digits := make([]int, 0, 14)
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits = append(digits, int(r-'0'))
		case r == '.' || r == '-' || r == '/' || r == ' ':
		default:
			return "", false
		}
	}
	if len(digits) != 11 && len(digits) != 14 {
		return "", false
	}
	allSame := true
	for _, d := range digits {
		if d != digits[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return "", false
	}
	valid := false
	if len(digits) == 11 {
		valid = validCPF(digits)
	} else {
		valid = validCNPJ(digits)
	}
	if !valid {
		return "", false
	}
	out := make([]byte, len(digits))
	for i, d := range digits {
		out[i] = byte('0' + d)
	}
	return string(out), true
}

func validCPF(d []int) bool {
	check := func(n int) int {
		sum := 0
		for i := 0; i < n; i++ {
			sum += d[i] * (n + 1 - i)
		}
		r := (sum * 10) % 11
		if r == 10 {
			return 0
		}
		return r
	}
	return check(9) == d[9] && check(10) == d[10]
}

func validCNPJ(d []int) bool {
	w1 := []int{5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	w2 := []int{6, 5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	check := func(w []int) int {
		sum := 0
		for i, weight := range w {
			sum += d[i] * weight
		}
		r := sum % 11
		if r < 2 {
			return 0
		}
		return 11 - r
	}
	return check(w1) == d[12] && check(w2) == d[13]
}
