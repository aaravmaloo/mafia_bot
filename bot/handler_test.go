package bot

import (
	"testing"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestExtractInputSupportsInteractivePayloads(t *testing.T) {
	tests := []struct {
		name string
		msg  *waProto.Message
		want string
	}{
		{
			name: "plain conversation",
			msg:  &waProto.Message{Conversation: proto.String("!join")},
			want: "!join",
		},
		{
			name: "extended text",
			msg: &waProto.Message{
				ExtendedTextMessage: &waProto.ExtendedTextMessage{Text: proto.String("!nominate 2")},
			},
			want: "!nominate 2",
		},
		{
			name: "native flow quick_reply response",
			msg: &waProto.Message{
				InteractiveResponseMessage: &waProto.InteractiveResponseMessage{
					InteractiveResponseMessage: &waProto.InteractiveResponseMessage_NativeFlowResponseMessage_{
						NativeFlowResponseMessage: &waProto.InteractiveResponseMessage_NativeFlowResponseMessage{
							Name:       proto.String("quick_reply"),
							ParamsJSON: proto.String(`{"id":"!kill 3","display_text":"Kill Rohan"}`),
						},
					},
				},
			},
			want: "!kill 3",
		},
		{
			name: "native flow single_select response",
			msg: &waProto.Message{
				InteractiveResponseMessage: &waProto.InteractiveResponseMessage{
					InteractiveResponseMessage: &waProto.InteractiveResponseMessage_NativeFlowResponseMessage_{
						NativeFlowResponseMessage: &waProto.InteractiveResponseMessage_NativeFlowResponseMessage{
							Name:       proto.String("single_select"),
							ParamsJSON: proto.String(`{"id":"!nominate 4"}`),
						},
					},
				},
			},
			want: "!nominate 4",
		},
		{
			name: "template button reply",
			msg: &waProto.Message{
				TemplateButtonReplyMessage: &waProto.TemplateButtonReplyMessage{
					SelectedID: proto.String("!guilty"),
				},
			},
			want: "!guilty",
		},
		{
			name: "buttons response",
			msg: &waProto.Message{
				ButtonsResponseMessage: &waProto.ButtonsResponseMessage{
					SelectedButtonID: proto.String("!notguilty"),
				},
			},
			want: "!notguilty",
		},
		{
			name: "list response",
			msg: &waProto.Message{
				ListResponseMessage: &waProto.ListResponseMessage{
					SingleSelectReply: &waProto.ListResponseMessage_SingleSelectReply{
						SelectedRowID: proto.String("!save 1"),
					},
				},
			},
			want: "!save 1",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractInput(tc.msg); got != tc.want {
				t.Fatalf("extractInput() = %q, want %q", got, tc.want)
			}
		})
	}
}
