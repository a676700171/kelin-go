package auth

import "kelin-go/internal/legacy"

// These are the SqlError fields visible in Exception.ToString, in source order.
// They are not a claim to reproduce every provider diagnostic property.
type WAPFavoritesSQLMessage struct {
	Number, State, Class int
	Message              legacy.Text
}

type WAPFavoritesListSQLFillError struct {
	Messages           []WAPFavoritesSQLMessage
	ClientConnectionID string
}

func (*WAPFavoritesListSQLFillError) Error() string {
	return "original favorites List Fill SQL failure"
}

// This fixed CLR4/zh-CN Fill stack was captured from the original DLL, not
// assembled from a generic SQL number. Messages and connection ID stay dynamic.
const favoritesSQLFillStack = "\r\n   \u5728 System.Data.SqlClient.SqlConnection.OnError(SqlException exception, Boolean breakConnection, Action`1 wrapCloseInAction)" +
	"\r\n   \u5728 System.Data.SqlClient.TdsParser.ThrowExceptionAndWarning(TdsParserStateObject stateObj, Boolean callerHasConnectionLock, Boolean asyncClose)" +
	"\r\n   \u5728 System.Data.SqlClient.TdsParser.TryRun(RunBehavior runBehavior, SqlCommand cmdHandler, SqlDataReader dataStream, BulkCopySimpleResultSet bulkCopyHandler, TdsParserStateObject stateObj, Boolean& dataReady)" +
	"\r\n   \u5728 System.Data.SqlClient.SqlDataReader.TryConsumeMetaData()" +
	"\r\n   \u5728 System.Data.SqlClient.SqlDataReader.get_MetaData()" +
	"\r\n   \u5728 System.Data.SqlClient.SqlCommand.FinishExecuteReader(SqlDataReader ds, RunBehavior runBehavior, String resetOptionsString, Boolean isInternal, Boolean forDescribeParameterEncryption, Boolean shouldCacheForAlwaysEncrypted)" +
	"\r\n   \u5728 System.Data.SqlClient.SqlCommand.RunExecuteReaderTds(CommandBehavior cmdBehavior, RunBehavior runBehavior, Boolean returnStream, Boolean async, Int32 timeout, Task& task, Boolean asyncWrite, Boolean inRetry, SqlDataReader ds, Boolean describeParameterEncryptionRequest)" +
	"\r\n   \u5728 System.Data.SqlClient.SqlCommand.RunExecuteReader(CommandBehavior cmdBehavior, RunBehavior runBehavior, Boolean returnStream, String method, TaskCompletionSource`1 completion, Int32 timeout, Task& task, Boolean& usedCache, Boolean asyncWrite, Boolean inRetry)" +
	"\r\n   \u5728 System.Data.SqlClient.SqlCommand.RunExecuteReader(CommandBehavior cmdBehavior, RunBehavior runBehavior, Boolean returnStream, String method)" +
	"\r\n   \u5728 System.Data.SqlClient.SqlCommand.ExecuteReader(CommandBehavior behavior, String method)" +
	"\r\n   \u5728 System.Data.Common.DbDataAdapter.FillInternal(DataSet dataset, DataTable[] datatables, Int32 startRecord, Int32 maxRecords, String srcTable, IDbCommand command, CommandBehavior behavior)" +
	"\r\n   \u5728 System.Data.Common.DbDataAdapter.Fill(DataSet dataSet, Int32 startRecord, Int32 maxRecords, String srcTable, IDbCommand command, CommandBehavior behavior)" +
	"\r\n   \u5728 System.Data.Common.DbDataAdapter.Fill(DataSet dataSet)" +
	"\r\n   \u5728 KeLin.ClassManager.ExUtility.DbHelperSQL.ExecuteDataset(SqlConnection connection, CommandType commandType, String commandText, SqlParameter[] commandParameters)" +
	"\r\n   \u5728 KeLin.ClassManager.ExUtility.DbHelperSQL.ExecuteDataset(String connectionString, CommandType commandType, String commandText, SqlParameter[] commandParameters)" +
	"\r\n   \u5728 KeLin.ClassManager.DAL.favdetail_DAL.GetListVo(Int64 PageSize, Int64 PageIndex, String strWhere, String ShowFldName, String OrderfldName, Int64 TotalCount, Int64 OrderType)" +
	"\r\n   \u5728 KeLin.WebSite.bbs.FavList.showclass()"

func favoritesSQLFillText(e *WAPFavoritesListSQLFillError) (legacy.Text, bool) {
	if e == nil || len(e.Messages) != 2 || !favoritesSQLConnectionID(e.ClientConnectionID) {
		return nil, false
	}
	for i, number := range []int{105, 102} {
		m := e.Messages[i]
		if m.Number != number || m.State != 1 || m.Class != 15 || len(m.Message) == 0 {
			return nil, false
		}
	}
	t := legacy.TextFromString
	return concatWAPGateText(t("System.Data.SqlClient.SqlException (0x80131904): "), e.Messages[0].Message,
		t("\r\n"), e.Messages[1].Message, t(favoritesSQLFillStack), t("\r\nClientConnectionId:"),
		t(e.ClientConnectionID), t("\r\nError Number:105,State:1,Class:15")), true
}

func favoritesSQLConnectionID(id string) bool {
	if len(id) != 36 || id[14] != '4' || (id[19] != '8' && id[19] != '9' && id[19] != 'a' && id[19] != 'b') {
		return false
	}
	for i, c := range []byte(id) {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
