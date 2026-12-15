// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

import "fmt"

// standInQuerySQL is "an import row of message alias belongs to a departed
// member whose stand-in passes standIn, and that stand-in may open the
// message". The member test comes first and uses idx_app_user_mail_standin, so
// a reader who stands in for nobody never reaches the function. The function
// is defined by the migration that threadverdict.StandInFunctionsSQL renders.
func standInQuerySQL(alias, standIn string) string {
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM capture_import standin_import
	  JOIN app_user departed ON departed.id = standin_import.user_id AND %[2]s
	 WHERE standin_import.activity_id = %[1]s.id
	   AND public.standin_for(%[1]s.id, standin_import.user_id) = departed.mail_standin_user_id)`, alias, standIn)
}

// StandInReadsSQL is "an active colleague standing in for a departed member
// on message alias is in the member set". The read arm composes it.
func StandInReadsSQL(alias, members string) string {
	return standInQuerySQL(alias, "departed.mail_standin_user_id IN ("+members+")")
}

// standInReaderOutsideSQL is the existential twin of StandInReadsSQL: some
// active colleague stands in on message alias who is not in the excluded set.
func standInReaderOutsideSQL(alias, excluded string) string {
	return standInQuerySQL(alias, "departed.mail_standin_user_id NOT IN ("+excluded+")")
}

// StandInOpensMemberMailSQL is "the seat expression stands in for the member
// expression on message alias". The held list and the thread decision ask it
// of one member at a time.
func StandInOpensMemberMailSQL(alias, member, standIn string) string {
	return fmt.Sprintf(`public.standin_for(%[1]s.id, %[2]s) = %[3]s`, alias, member, standIn)
}
