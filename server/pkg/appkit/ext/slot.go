package ext

import "fmt"

// SingleSlot 单槽扩展点：内核提供默认实现，最多允许一个模块替换；冲突时返回错误。
type SingleSlot[T any] struct {
	name     string
	value    T
	replaced bool
	owner    string
}

func NewSingleSlot[T any](name string, def T) *SingleSlot[T] {
	return &SingleSlot[T]{name: name, value: def}
}

func (s *SingleSlot[T]) Replace(moduleName string, impl T) error {
	if s.replaced {
		return fmt.Errorf("扩展点 %s 冲突：模块 %q 与 %q 不能同时替换同一单槽", s.name, s.owner, moduleName)
	}
	s.value = impl
	s.replaced = true
	s.owner = moduleName
	return nil
}

func (s *SingleSlot[T]) Get() T { return s.value }

func (s *SingleSlot[T]) Replaced() bool { return s.replaced }

func (s *SingleSlot[T]) Owner() string { return s.owner }

// MultiSlot 多槽扩展点：允许多个模块按拓扑顺序追加。
type MultiSlot[T any] struct {
	items []SlotItem[T]
}

type SlotItem[T any] struct {
	Owner string
	Value T
}

func NewMultiSlot[T any]() *MultiSlot[T] {
	return &MultiSlot[T]{}
}

func (m *MultiSlot[T]) Add(moduleName string, item T) {
	m.items = append(m.items, SlotItem[T]{Owner: moduleName, Value: item})
}

func (m *MultiSlot[T]) Items() []SlotItem[T] {
	return m.items
}
