package blackout

import "golang.org/x/net/html"

// Helper function to extract text from a node and its children
func getText(n *html.Node) string {
	var text string
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			text += c.Data
		} else if c.Type == html.ElementNode {
			text += getText(c)
		}
	}
	return text
}

func findElement(elementType string, elementName string, n *html.Node) *html.Node {
	if n.Type == html.ElementNode && n.Data == elementType {
		if elementName == "" {
			return n
		}

		for _, attr := range n.Attr {
			if attr.Key == "class" && attr.Val == elementName {
				return n
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if element := findElement(elementType, elementName, c); element != nil {
			return element
		}
	}
	return nil
}
