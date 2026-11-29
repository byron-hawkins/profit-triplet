const (
	ItemFree = iota
	ItemTwin
	ItemNode
)

// maybe one more type that only permits {T,N}, to exclude {F} from the dag?
type Item interface {
	ItemType() int
	Price() int
	Links() *Linkage
}

type Linkage struct {
	in  []Item
	out []Item
}

type Free struct {
	price int
	dag   *Linkage
}

func (free *Free) ItemType() int   { return ItemFree }
func (free *Free) Price() int      { return free.price }
func (free *Free) Links() *Linkage { return free.dag }

func MakeFree(price int) Free { return Free{price, &Linkage{make([]Item, 0), make([]Item, 0)}} }

type Twin struct {
	node *Node
	dag  *Linkage
}

func (twin *Twin) ItemType() int   { return ItemTwin }
func (twin *Twin) Price() int      { return twin.node.Price() }
func (twin *Twin) Links() *Linkage { return twin.dag }

type Node struct {
	price int
	dag   *Linkage
	twins []*Twin
}

func (node *Node) ItemType() int   { return ItemNode }
func (node *Node) Price() int      { return node.price }
func (node *Node) Links() *Linkage { return node.dag }
func (node *Node) Transfer(twin *Twin) {
	twin.node = node
	node.twins = append(node.twins, twin)
}
func (node *Node) Join(free *Free) *Twin {
	twin := &Twin{node, free.Links()}
	node.twins = append(node.twins, twin)
	return twin
}
