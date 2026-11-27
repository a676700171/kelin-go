package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPAdShowWritePending = errors.New("original advertisement write operation is outside the verified domain")

type WAPAdShowWriteParameter struct {
	Name  legacy.Text
	Type  int32
	Value any
}

type WAPAdShowWriteSteps struct {
	NewParameter      func(legacy.Text, int32) (*WAPAdShowWriteParameter, error)
	GetValue          func(*WAPAdShowModel, string) (any, error)
	NewConnection     func() (any, error)
	Open              func(any) error
	NewCommand        func() (any, error)
	Prepare           func(any, any, legacy.Text, int32) error
	Attach            func(any, *WAPAdShowWriteParameter) error
	ExecuteScalar     func(any) (any, error)
	ExecuteNonQuery   func(any) (int32, error)
	Clear             func(any) error
	DisposeCommand    func(any) error
	DisposeConnection func(any) error
	ConvertInt32      func(any) (int32, error)
}

const WAPAdShowAddSourceSQL = "insert into sys_ad_show(siteid,systype,secondShowTop,secondShowDown,threeShowTop,threeShowDown,HangBiaoShi,makerID) values (@siteid,@systype,@secondShowTop,@secondShowDown,@threeShowTop,@threeShowDown,@HangBiaoShi,@makerID);select @@IDENTITY"
const WAPAdShowUpdateSourceSQL = "update sys_ad_show set siteid=@siteid,systype=@systype,secondShowTop=@secondShowTop,secondShowDown=@secondShowDown,threeShowTop=@threeShowTop,threeShowDown=@threeShowDown,HangBiaoShi=@HangBiaoShi,makerid=@makerid where id=@id  "

type WAPAdShowIdentityDBNullError struct{}

func (*WAPAdShowIdentityDBNullError) Error() string {
	return "original DBNull to Int32 identity conversion"
}
func (*WAPAdShowIdentityDBNullError) CLRType() string { return "System.InvalidCastException" }

func ConvertWAPAdShowIdentityInt32(value any) (int32, error) {
	if value == nil {
		return 1, nil
	}
	switch v := value.(type) {
	case int64:
		return ConvertWAPLinkListInt32(v)
	case int32:
		return v, nil
	case *WAPCountDBNull:
		if v == nil {
			return 0, ErrWAPAdShowWritePending
		}
		return 0, &WAPAdShowIdentityDBNullError{}
	default:
		return 0, fmt.Errorf("%w: identity Convert.ToInt32 object", ErrWAPAdShowWritePending)
	}
}

func adShowWriteValue(model *WAPAdShowModel, name string) (any, error) {
	if model == nil {
		return nil, legacy.ErrCLRNullString
	}
	var value any
	switch name {
	case "id":
		value = model.ID
	case "siteid":
		value = model.SiteID
	case "systype":
		value = model.SysType
	case "secondShowTop":
		value = model.SecondShowTop
	case "secondShowDown":
		value = model.SecondShowDown
	case "threeShowTop":
		value = model.ThreeShowTop
	case "threeShowDown":
		value = model.ThreeShowDown
	case "HangBiaoShi":
		value = model.HangBiaoShi
	case "makerID", "makerid":
		value = model.MakerID
	default:
		return nil, ErrWAPAdShowWritePending
	}
	if text, ok := value.(legacy.Text); ok && text == nil {
		return nil, nil
	}
	return value, nil
}

func captureWAPAdShowWrite(model *WAPAdShowModel, update bool, p WAPAdShowWriteSteps) ([]*WAPAdShowWriteParameter, error) {
	names := []string{"siteid", "systype", "secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown", "HangBiaoShi", "makerID"}
	types := []int32{0, 12, 12, 12, 12, 12, 8, 0}
	if update {
		names = []string{"id", "siteid", "systype", "secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown", "HangBiaoShi", "makerid"}
		types = []int32{0, 0, 12, 12, 12, 12, 12, 8, 0}
	}
	params := make([]*WAPAdShowWriteParameter, len(names))
	for i, name := range names {
		var err error
		if p.NewParameter != nil {
			params[i], err = p.NewParameter(legacy.TextFromString("@"+name), types[i])
		} else {
			params[i] = &WAPAdShowWriteParameter{Name: legacy.TextFromString("@" + name), Type: types[i]}
		}
		if err != nil {
			return nil, err
		}
	}
	get := p.GetValue
	if get == nil {
		get = adShowWriteValue
	}
	for i, name := range names {
		receiver := params[i]
		if name == "makerID" {
			name = "makerid"
		}
		value, err := get(model, name)
		if err != nil {
			return nil, err
		}
		if receiver == nil {
			return nil, legacy.ErrCLRNullString
		}
		receiver.Value = value
	}
	return params, nil
}

func adShowWriteMissing(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPAdShowWritePending, stage)
}

func executeWAPAdShowWrite(params []*WAPAdShowWriteParameter, update bool, p WAPAdShowWriteSteps) (scalar any, err error) {
	if p.NewConnection == nil {
		return nil, adShowWriteMissing("connection constructor")
	}
	connection, err := p.NewConnection()
	if err != nil {
		return nil, err
	}
	// Each original finally overwrites the earlier failure; never join errors.
	defer func() {
		if !wapNullModelReference(connection) {
			if p.DisposeConnection == nil {
				scalar, err = nil, adShowWriteMissing("connection Dispose")
				return
			}
			if failure := p.DisposeConnection(connection); failure != nil {
				scalar, err = nil, failure
			}
		}
	}()
	if wapNullModelReference(connection) {
		return nil, legacy.ErrCLRNullString
	}
	if p.Open == nil {
		return nil, adShowWriteMissing("Open")
	}
	if err := p.Open(connection); err != nil {
		return nil, err
	}
	if p.NewCommand == nil {
		return nil, adShowWriteMissing("command constructor")
	}
	command, err := p.NewCommand()
	if err != nil {
		return nil, err
	}
	defer func() {
		if !wapNullModelReference(command) {
			if p.DisposeCommand == nil {
				scalar, err = nil, adShowWriteMissing("command Dispose")
				return
			}
			if failure := p.DisposeCommand(command); failure != nil {
				scalar, err = nil, failure
			}
		}
	}()
	if wapNullModelReference(command) {
		return nil, legacy.ErrCLRNullString
	}
	if p.Prepare == nil {
		return nil, adShowWriteMissing("Prepare")
	}
	source := WAPAdShowAddSourceSQL
	if update {
		source = WAPAdShowUpdateSourceSQL
	}
	if err := p.Prepare(command, connection, legacy.TextFromString(source), 120); err != nil {
		return nil, err
	}
	for _, parameter := range params {
		if parameter == nil {
			return nil, legacy.ErrCLRNullString
		}
		text, isText := parameter.Value.(legacy.Text)
		if parameter.Value == nil || isText && text == nil {
			parameter.Value = &WAPCountDBNull{}
		}
		if p.Attach == nil {
			return nil, adShowWriteMissing("AttachParameters")
		}
		if err := p.Attach(command, parameter); err != nil {
			return nil, err
		}
	}
	if update {
		if p.ExecuteNonQuery == nil {
			return nil, adShowWriteMissing("ExecuteNonQuery")
		}
		if _, err := p.ExecuteNonQuery(command); err != nil {
			return nil, err
		}
	} else {
		if p.ExecuteScalar == nil {
			return nil, adShowWriteMissing("ExecuteScalar")
		}
		scalar, err = p.ExecuteScalar(command)
		if err != nil {
			return nil, err
		}
	}
	if p.Clear == nil {
		return nil, adShowWriteMissing("Parameters.Clear")
	}
	if err := p.Clear(command); err != nil {
		return nil, err
	}
	return scalar, nil
}

func AddWAPAdShowModel(model *WAPAdShowModel, p WAPAdShowWriteSteps) (int32, error) {
	params, err := captureWAPAdShowWrite(model, false, p)
	if err != nil {
		return 0, err
	}
	scalar, err := executeWAPAdShowWrite(params, false, p)
	if err != nil {
		return 0, err
	}
	if scalar == nil {
		return 1, nil
	}
	convert := p.ConvertInt32
	if convert == nil {
		convert = ConvertWAPAdShowIdentityInt32
	}
	return convert(scalar)
}

func UpdateWAPAdShowModel(model *WAPAdShowModel, p WAPAdShowWriteSteps) error {
	params, err := captureWAPAdShowWrite(model, true, p)
	if err != nil {
		return err
	}
	_, err = executeWAPAdShowWrite(params, true, p)
	return err
}
