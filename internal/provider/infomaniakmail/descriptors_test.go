package infomaniakmail

// The registered descriptors under the names the tests use.
var (
	foldersList, messagesList, messagesGet, attachmentsGet = tools.FoldersList, tools.MessagesList,
		tools.MessagesGet, tools.AttachmentsGet
	messagesFlag, messagesMove, messagesDelete, messagesExpunge = tools.MessagesFlag, tools.MessagesMove,
		tools.MessagesDelete, tools.MessagesExpunge
	draftsCreate, draftsUpdate, draftsDelete = tools.DraftsCreate, tools.DraftsUpdate, tools.DraftsDelete
	messagesSend, draftsSend                 = tools.MessagesSend, tools.DraftsSend
)
