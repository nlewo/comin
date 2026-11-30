package cmd

import (
	"testing"

	"github.com/gen2brain/beeep"
	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestSetAppName(t *testing.T) {
	old := beeep.AppName
	t.Cleanup(func() { beeep.AppName = old })

	t.Run("custom title", func(t *testing.T) {
		beeep.AppName = "DefaultAppName"
		setAppName("foo")
		assert.Equal(t, "foo", beeep.AppName)
	})

	t.Run("default title", func(t *testing.T) {
		beeep.AppName = "DefaultAppName"
		def := desktopCmd.Flags().Lookup("title").DefValue
		setAppName(def)
		assert.Equal(t, "comin", beeep.AppName)
	})
}

func TestPendingRebootMessage(t *testing.T) {
	t.Run("reboot pending", func(t *testing.T) {
		state := &protobuf.State{NeedToReboot: wrapperspb.Bool(true)}
		assert.Equal(t, rebootRequiredMessage, pendingRebootMessage(state))
	})

	t.Run("no reboot pending", func(t *testing.T) {
		state := &protobuf.State{NeedToReboot: wrapperspb.Bool(false)}
		assert.Empty(t, pendingRebootMessage(state))
	})

	t.Run("unset", func(t *testing.T) {
		assert.Empty(t, pendingRebootMessage(&protobuf.State{}))
		assert.Empty(t, pendingRebootMessage(nil))
	})
}
