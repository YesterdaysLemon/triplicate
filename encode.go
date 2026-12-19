package triplicate

import "strings"

// Encode builds one representative of a decision list. The first chromosome
// sets the switch and priority, the second makes questions, the third answers.
// The final conditional has a dormant alternative that returns the fallback.
func Encode(rules []Rule) (string, error) {
	if err := validate(rules); err != nil {
		return "", err
	}
	sockets := []string{"AAA", "AAC", "AAG", "AAT", "ACA", "ACC", "ACG"}[:len(rules)]
	scaffold := "TTT ATA TTT CGA TTA TTT CCC TGC " + strings.Join(sockets, " ") + " GGG TTT AAT TTT"
	part := func(role, site string, value int) string {
		return "CCC " + role + " " + site + " " + values[value][0] + " GGG"
	}
	questions, answers := []string{"TTT TTA ATA"}, []string{"ATA TTT TTA"}
	for i, r := range rules {
		s := sockets[i]
		questions = append(questions, part("TAC", s, r.Test), "TTT ATA")
		answer := part("TCC", s, r.Result)
		if i == len(rules)-2 {
			alternative := part("TCC", s, rules[i+1].Result)
			answer = "CCA " + answer + " TTT CCT " + alternative
		}
		answers = append(answers, answer, "ATA TTT")
	}
	return scaffold + "\n" + strings.Join(questions, " ") + "\n" + strings.Join(answers, " ") + "\n", nil
}
