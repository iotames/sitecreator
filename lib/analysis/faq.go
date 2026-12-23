package analysis

import (
	"strings"

	"golang.org/x/net/html"
)

// extractFAQs 在 FAQ 标题作用域或 details/accordion 结构中提取问答。
func extractFAQs(root *html.Node) []QA {
	var nodes []*html.Node
	walk(root, func(node *html.Node) {
		nodes = append(nodes, node)
	})
	var faqs []QA
	for i, node := range nodes {
		if len(faqs) >= 20 {
			break
		}
		if !isFAQHeading(node) {
			continue
		}
		level := headingLevel(node)
		for j := i + 1; j < len(nodes) && len(faqs) < 20; j++ {
			current := nodes[j]
			if nextLevel := headingLevel(current); nextLevel > 0 && nextLevel <= level {
				break
			}
			if !isFAQQuestion(current) {
				continue
			}
			question := truncate(nodeText(current), 180)
			if question == "" || hasQuestion(faqs, question) {
				continue
			}
			faqs = append(faqs, QA{Question: question, Answer: truncate(findFAQAnswer(current, root, question), 600)})
		}
	}
	if len(faqs) > 0 {
		return faqs
	}
	walk(root, func(node *html.Node) {
		if len(faqs) >= 20 || node.Type != html.ElementNode || node.Data != "details" {
			return
		}
		summary := findFirst(node, "summary")
		if summary == nil {
			return
		}
		question := truncate(nodeText(summary), 180)
		if question == "" || hasQuestion(faqs, question) {
			return
		}
		answer := strings.TrimSpace(strings.TrimPrefix(nodeText(node), question))
		faqs = append(faqs, QA{Question: question, Answer: truncate(answer, 600)})
	})
	return faqs
}

func isFAQHeading(node *html.Node) bool {
	if node.Type != html.ElementNode {
		return false
	}
	if headingLevel(node) == 0 || headingLevel(node) > 3 {
		return false
	}
	text := strings.ToLower(nodeText(node))
	return strings.Contains(text, "faq") || strings.Contains(text, "frequently asked") || strings.Contains(text, "questions")
}

func headingLevel(node *html.Node) int {
	if node == nil || node.Type != html.ElementNode || len(node.Data) != 2 || node.Data[0] != 'h' || node.Data[1] < '1' || node.Data[1] > '6' {
		return 0
	}
	return int(node.Data[1] - '0')
}

func isFAQQuestion(node *html.Node) bool {
	if node == nil || node.Type != html.ElementNode {
		return false
	}
	switch node.Data {
	case "h3", "h4", "summary":
		return true
	}
	return hasClassHint(node, "faq-question", "accordion-title", "accordion-item-title", "toggle-title") && node.Data != "section"
}

func findFAQAnswer(node, root *html.Node, question string) string {
	if node.Data == "summary" && node.Parent != nil && node.Parent.Data == "details" {
		if answer := strings.TrimSpace(strings.TrimPrefix(nodeText(node.Parent), question)); answer != "" {
			return answer
		}
	}
	current := node
	for depth := 0; depth < 3 && current != nil && current != root.Parent; depth++ {
		for sibling := current.NextSibling; sibling != nil; sibling = sibling.NextSibling {
			if sibling.Type != html.ElementNode {
				continue
			}
			if isFAQQuestion(sibling) || headingLevel(sibling) > 0 {
				return ""
			}
			text := truncate(nodeText(sibling), 600)
			if text != "" && text != question {
				return text
			}
		}
		current = current.Parent
	}
	return ""
}

func hasQuestion(faqs []QA, question string) bool {
	for _, item := range faqs {
		if item.Question == question {
			return true
		}
	}
	return false
}
