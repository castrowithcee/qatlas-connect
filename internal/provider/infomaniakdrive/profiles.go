package infomaniakdrive

import "github.com/castrowithcee/qatlas-connect/internal/config"

// toolProfiles is the visible starting selection the setup offers.
func toolProfiles() []config.ToolProfile {
	return []config.ToolProfile{{
		ID: "read", Title: "Read files", Recommended: true,
		Description: "lists the reachable drives, lists folder contents page by page, and reads file and " +
			"folder metadata and bounded content, lists the trash, or writes a file to a released local path; " +
			"changes nothing in kDrive",
		Tools: []string{drivesList.ID, filesList.ID, filesStat.ID, filesGet.ID, filesDownload.ID, trashListDescriptor.ID},
	}, {
		ID: "write", Title: "Read and organise files",
		Description: "also creates a confirmed folder and renames, moves, or copies one confirmed file or " +
			"folder inside one drive; never uploads, shares, or deletes",
		Tools: []string{drivesList.ID, filesList.ID, filesStat.ID, filesGet.ID, filesDownload.ID, foldersCreate.ID,
			filesRename.ID, filesMove.ID, filesCopy.ID},
	}, {
		ID: "upload", Title: "Read and upload files",
		Description: "also uploads one confirmed new file into a folder of a drive, or replaces the content of one " +
			"file given its current etag, from a released local file or inline up to 4 MiB; never shares or deletes",
		Tools: []string{drivesList.ID, filesList.ID, filesStat.ID, filesGet.ID, filesDownload.ID, filesUpload.ID,
			filesReplace.ID},
	}}
}
