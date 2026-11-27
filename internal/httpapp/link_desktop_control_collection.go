package httpapp

// Buffer is the native-capacity array; Size/Version are separate committed
// fields. The existing tree collection exposes live Count/Item from this owner.
type linkDesktopControlCollectionState struct {
	Owner            *linkDesktopControlRuntime
	ReadOnlyOwner    *linkDesktopControlLifecycleOwner
	Collection       *linkDesktopControlTreeCollection
	Buffer           []*linkDesktopControlTree
	Size             int32
	Version          int32
	DefaultCapacity  int32
	GrowthFactor     int32
	Allocate         func(int32) ([]*linkDesktopControlTree, error)
	Equals           func(*linkDesktopControlTree, *linkDesktopControlTree) (bool, error)
	AddOverride      func(*linkDesktopControlTree) error
	IndexOfOverride  func(*linkDesktopControlTree) (int32, error)
	RemoveAtOverride func(int32) error
	Added            func(*linkDesktopControlTree, int32) error
	Removed          func(*linkDesktopControlTree) error
}

func newLinkDesktopControlCollection(owner *linkDesktopControlRuntime, capacity, growth int32) (*linkDesktopControlCollectionState, error) {
	if owner == nil {
		return nil, linkDesktopStateFailure("ArgumentNullException", "owner")
	}
	c := &linkDesktopControlCollectionState{Owner: owner, ReadOnlyOwner: owner.Owner.Lifecycle, DefaultCapacity: capacity, GrowthFactor: growth, Collection: &linkDesktopControlTreeCollection{}}
	c.Collection.Count = func() (int32, error) { return c.Size, nil }
	c.Collection.Item = c.item
	return c, nil
}

func newLinkDesktopControlCollectionDefault(owner *linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error) {
	return newLinkDesktopControlCollection(owner, 5, 4)
}

func (c *linkDesktopControlCollectionState) attach() error {
	b := c.Owner.Life.Loading
	if b.Node.Children != nil && b.Node.Children != c.Collection {
		return linkDesktopStateObjectPending("Control already owns another collection")
	}
	b.Occasional = true
	b.Node.Children = c.Collection
	return nil
}

func (c *linkDesktopControlCollectionState) updateView() {
	// Only Count/Item are authoritative when deliberately inspecting malformed
	// private fields; the convenience Items view cannot express an invalid Size.
	if c.Size >= 0 && int64(c.Size) <= int64(len(c.Buffer)) {
		c.Collection.Items = c.Buffer[:c.Size]
	} else {
		c.Collection.Items = nil
	}
}

func (c *linkDesktopControlCollectionState) newArray(length int32) ([]*linkDesktopControlTree, error) {
	if length < 0 {
		return nil, linkDesktopStateFailure("OverflowException", "newarr Control")
	}
	if c.Allocate != nil {
		array, err := c.Allocate(length)
		if err != nil {
			return nil, err
		}
		if array == nil || int64(len(array)) != int64(length) {
			return nil, linkDesktopStateObjectPending("Control[] allocator violated length/null contract")
		}
		return array, nil
	}
	return make([]*linkDesktopControlTree, int(length)), nil
}

func linkDesktopControlArrayAt(array []*linkDesktopControlTree, index int32) (*linkDesktopControlTree, error) {
	if array == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Control[] ldelem.ref")
	}
	if index < 0 || int64(index) >= int64(len(array)) {
		return nil, linkDesktopStateFailure("IndexOutOfRangeException", "Control[] index")
	}
	return array[index], nil
}

func linkDesktopControlArrayStore(array []*linkDesktopControlTree, index int32, value *linkDesktopControlTree) error {
	if _, err := linkDesktopControlArrayAt(array, index); err != nil {
		return err
	}
	array[index] = value
	return nil
}

func linkDesktopControlArrayCopy(source []*linkDesktopControlTree, sourceIndex int32, destination []*linkDesktopControlTree, destinationIndex, count int32) error {
	if source == nil || destination == nil {
		return linkDesktopStateFailure("ArgumentNullException", "Array.Copy array")
	}
	if sourceIndex < 0 || destinationIndex < 0 || count < 0 {
		return linkDesktopStateFailure("ArgumentOutOfRangeException", "Array.Copy index/length")
	}
	if int64(sourceIndex)+int64(count) > int64(len(source)) || int64(destinationIndex)+int64(count) > int64(len(destination)) {
		return linkDesktopStateFailure("ArgumentException", "Array.Copy range")
	}
	copy(destination[destinationIndex:destinationIndex+count], source[sourceIndex:sourceIndex+count])
	return nil
}

func (c *linkDesktopControlCollectionState) item(index int32) (*linkDesktopControlTree, error) {
	if index < 0 || index >= c.Size {
		return nil, linkDesktopStateFailure("ArgumentOutOfRangeException", "index")
	}
	return linkDesktopControlArrayAt(c.Buffer, index)
}

func (c *linkDesktopControlCollectionState) writable() error {
	message := c.ReadOnlyOwner.ReadOnly[c.Collection]
	if message != nil {
		return linkDesktopStateFailure("Web.HttpException", message.String())
	}
	return nil
}

func (c *linkDesktopControlCollectionState) added(child *linkDesktopControlTree, index int32) error {
	if c.Added != nil {
		return c.Added(child, index)
	}
	if c.Owner == nil {
		return linkDesktopStateFailure("NullReferenceException", "ControlCollection owner.AddedControl")
	}
	r, err := c.Owner.Owner.child(child)
	if err != nil {
		return err
	}
	return c.Owner.Life.addedControl(r.Life, index)
}

func (c *linkDesktopControlCollectionState) removed(child *linkDesktopControlTree) error {
	if c.Removed != nil {
		return c.Removed(child)
	}
	if c.Owner == nil {
		return linkDesktopStateFailure("NullReferenceException", "ControlCollection owner.RemovedControl")
	}
	r, err := c.Owner.Owner.child(child)
	if err != nil {
		return err
	}
	return c.Owner.removedControl(r)
}

func (c *linkDesktopControlCollectionState) add(child *linkDesktopControlTree) error {
	if child == nil {
		return linkDesktopStateFailure("ArgumentNullException", "child")
	}
	if err := c.writable(); err != nil {
		return err
	}
	if c.Buffer == nil {
		buffer, err := c.newArray(c.DefaultCapacity)
		if err != nil {
			return err
		}
		c.Buffer = buffer
		c.updateView()
	} else if int64(c.Size) >= int64(len(c.Buffer)) {
		buffer, err := c.newArray(int32(len(c.Buffer)) * c.GrowthFactor)
		if err != nil {
			return err
		}
		if err := linkDesktopControlArrayCopy(c.Buffer, 0, buffer, 0, int32(len(c.Buffer))); err != nil {
			return err
		}
		c.Buffer = buffer
		c.updateView()
	}
	index := c.Size
	if err := linkDesktopControlArrayStore(c.Buffer, index, child); err != nil {
		return err
	}
	c.Size++
	c.Version++
	c.updateView()
	return c.added(child, index)
}

func (c *linkDesktopControlCollectionState) addAt(index int32, child *linkDesktopControlTree) error {
	if index == -1 {
		if c.AddOverride != nil {
			return c.AddOverride(child)
		}
		return c.add(child)
	}
	if child == nil {
		return linkDesktopStateFailure("ArgumentNullException", "child")
	}
	if index < 0 || index > c.Size {
		return linkDesktopStateFailure("ArgumentOutOfRangeException", "index")
	}
	if err := c.writable(); err != nil {
		return err
	}
	if c.Buffer == nil {
		buffer, err := c.newArray(c.DefaultCapacity)
		if err != nil {
			return err
		}
		c.Buffer = buffer
		c.updateView()
	} else if int64(c.Size) >= int64(len(c.Buffer)) {
		buffer, err := c.newArray(int32(len(c.Buffer)) * c.GrowthFactor)
		if err != nil {
			return err
		}
		if err := linkDesktopControlArrayCopy(c.Buffer, 0, buffer, 0, index); err != nil {
			return err
		}
		if err := linkDesktopControlArrayStore(buffer, index, child); err != nil {
			return err
		}
		if err := linkDesktopControlArrayCopy(c.Buffer, index, buffer, index+1, c.Size-index); err != nil {
			return err
		}
		c.Buffer = buffer
		c.updateView()
	} else if index < c.Size {
		if err := linkDesktopControlArrayCopy(c.Buffer, index, c.Buffer, index+1, c.Size-index); err != nil {
			return err
		}
	}
	if err := linkDesktopControlArrayStore(c.Buffer, index, child); err != nil {
		return err
	}
	c.Size++
	c.Version++
	c.updateView()
	return c.added(child, index)
}

func (c *linkDesktopControlCollectionState) indexOf(value *linkDesktopControlTree) (int32, error) {
	if c.Buffer == nil {
		return -1, nil
	}
	buffer, count := c.Buffer, c.Size
	if count < 0 || int64(count) > int64(len(buffer)) {
		return -1, linkDesktopStateFailure("ArgumentOutOfRangeException", "Array.IndexOf count")
	}
	for i := int32(0); i < count; i++ {
		item := buffer[i]
		if item == nil || value == nil {
			if item == nil && value == nil {
				return i, nil
			}
			continue
		}
		if c.Equals == nil {
			return -1, linkDesktopStateObjectPending("EqualityComparer<Control>.Default/Object.Equals")
		}
		equal, err := c.Equals(item, value)
		if err != nil {
			return -1, err
		}
		if equal {
			return i, nil
		}
	}
	return -1, nil
}

func (c *linkDesktopControlCollectionState) remove(child *linkDesktopControlTree) error {
	indexOf := c.IndexOfOverride
	if indexOf == nil {
		indexOf = c.indexOf
	}
	index, err := indexOf(child)
	if err != nil || index < 0 {
		return err
	}
	if c.RemoveAtOverride != nil {
		return c.RemoveAtOverride(index)
	}
	return c.removeAt(index)
}

func (c *linkDesktopControlCollectionState) removeAt(index int32) error {
	if err := c.writable(); err != nil {
		return err
	}
	child, err := c.Collection.at(index)
	if err != nil {
		return err
	}
	c.Size--
	if index < c.Size {
		if err := linkDesktopControlArrayCopy(c.Buffer, index+1, c.Buffer, index, c.Size-index); err != nil {
			c.updateView()
			return err
		}
	}
	if err := linkDesktopControlArrayStore(c.Buffer, c.Size, nil); err != nil {
		c.updateView()
		return err
	}
	c.Version++
	c.updateView()
	return c.removed(child)
}
