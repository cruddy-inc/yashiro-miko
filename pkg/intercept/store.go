package intercept

// === LOADER ===
type Loader[T any] interface {
	Load() *T
}

type LoadFunc[T any] func() *T

func (f LoadFunc[T]) Load() *T {
	return f()
}

// === STORER ===
type Storer[T any] interface {
	Store(a *T)
}

type StoreFunc[T any] func(a *T)

func (f StoreFunc[T]) Store(a *T) {
	f(a)
}

// === Tsubaki KeyReroll ===
type StoreLoader[T any] interface {
	Load() *T
	Store(a *T)
	CompareAndSwap(old *T, new *T) bool
}

// While not fully a "Func" - it does help (the naming is simply for simplicity)
type StoreLoaderFunc[T any] struct {
	OnLoad           func() *T
	OnStore          func(a *T)
	OnCompareAndSwap func(old *T, new *T) bool
}

func (f StoreLoaderFunc[T]) Load() *T {
	return f.OnLoad()
}

func (f StoreLoaderFunc[T]) Store(a *T) {
	f.OnStore(a)
}

func (f StoreLoaderFunc[T]) CompareAndSwap(old *T, new *T) bool {
	return f.OnCompareAndSwap(old, new)
}
