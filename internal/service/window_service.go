package service

type WindowSwitcher interface {
	ShowMini(view string)
	ShowMain()
	TakeView() string
}

type WindowService struct {
	windows WindowSwitcher
}

func NewWindowService(windows WindowSwitcher) *WindowService {
	return &WindowService{windows: windows}
}

func (s *WindowService) ShowMini(view string) {
	s.windows.ShowMini(view)
}

func (s *WindowService) ShowMain() {
	s.windows.ShowMain()
}

func (s *WindowService) TakeView() string {
	return s.windows.TakeView()
}
