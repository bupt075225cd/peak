package security

// 口令加密信封：账本导出文件的用户自持加密。
//
// 落库的敏感字段是服务端信封加密，但导出文件会离开服务端、由用户自行保管，
// 若为明文 JSON，一旦落盘（电脑、网盘、备份）即失去全部保护。导出统一改为
// 用户口令派生密钥（Argon2id）+ AES-256-GCM 的单文件 JSON 信封：
//   - 口令只存在于用户脑中与本次请求内存中，不落库、不写日志；
//   - 解密只在导入时按需进行，口令丢失即文件永久不可解（导出时会提示）；
//   - 历史明文导出文件仍可导入（IsEncryptedExport 为 false 时不做解密）。

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

const (
	// ExportEnvelopeFormat 加密导出信封的格式标识（信封 JSON 的 format 字段）。
	ExportEnvelopeFormat = "peak-ledger-export-encrypted"
	// ExportEnvelopeVersion 当前信封格式版本；版本升级需同步迁移导入逻辑。
	ExportEnvelopeVersion = 1
	// ExportKDF 信封使用的 KDF 算法标识。
	ExportKDF = "argon2id"

	// ExportKDFTime / ExportKDFMemoryKiB / ExportKDFThreads Argon2id 默认参数：
	// 64MiB 内存、3 轮、2 线程，按单次导出百毫秒级开销换取对口令暴力的强抵抗。
	ExportKDFTime        uint32 = 3
	ExportKDFMemoryKiB   uint32 = 64 * 1024
	ExportKDFThreads     uint8  = 2
	// ExportKeySize 派生出的对称密钥长度（AES-256）。
	ExportKeySize uint32 = 32

	// ExportPassphraseMinLen / ExportPassphraseMaxLen 口令长度边界（按字节计，
	// 与 UTF-8 中文口令的字符数下限更接近：4 个汉字约 12 字节）。
	ExportPassphraseMinLen = 8
	ExportPassphraseMaxLen = 128

	// 信封解包时的参数上限：KDF 参数随信封存储，须防止恶意信封以超大
	// 内存/轮次参数触发服务端 DoS。
	exportKDFMemoryKiBMax uint32 = 512 * 1024
	exportKDFTimeMax      uint32 = 10
	exportKDFThreadsMax   uint8  = 8
)

var (
	// ErrPassphraseInvalid 口令长度不合法。
	ErrPassphraseInvalid = errors.New("security: 导出口令长度不合法")
	// ErrEnvelopeInvalid 信封字段缺失或参数越界。
	ErrEnvelopeInvalid = errors.New("security: 导出信封格式非法")
	// ErrEnvelopeUnsupported 信封版本或 KDF 不支持。
	ErrEnvelopeUnsupported = errors.New("security: 导出信封版本不支持")
)

// exportEnvelope 信封 JSON 结构；解密所需的全部元数据随文件自持。
type exportEnvelope struct {
	Format     string `json:"format"`
	Version    int    `json:"v"`
	KDF        string `json:"kdf"`
	Salt       string `json:"salt"`
	Time       uint32 `json:"time"`
	MemoryKiB  uint32 `json:"memory_kib"`
	Threads    uint8  `json:"threads"`
	Ciphertext string `json:"ciphertext"`
}

// ValidateExportPassphrase 校验导出口令长度边界。
func ValidateExportPassphrase(passphrase string) error {
	if n := len(passphrase); n < ExportPassphraseMinLen || n > ExportPassphraseMaxLen {
		return ErrPassphraseInvalid
	}
	return nil
}

// exportAAD 绑定信封格式与版本，防止密文被搬到其他信封或行字段中复用。
func exportAAD(version int) []byte {
	return Canonical(ExportEnvelopeFormat, fmt.Sprintf("v%d", version))
}

// deriveExportKey 以信封内的 KDF 参数从口令派生 AES 密钥。
func deriveExportKey(passphrase string, salt []byte, time uint32, memoryKiB uint32, threads uint8) []byte {
	return argon2.IDKey([]byte(passphrase), salt, time, memoryKiB, threads, ExportKeySize)
}

// SealExportEnvelope 用口令派生密钥（Argon2id）加密明文，输出可直接落盘的
// 单文件 JSON 信封。每次导出使用独立随机盐与 nonce。
func SealExportEnvelope(passphrase string, plaintext []byte) ([]byte, error) {
	if err := ValidateExportPassphrase(passphrase); err != nil {
		return nil, err
	}
	salt, err := randomBytes(16)
	if err != nil {
		return nil, err
	}
	sealed, err := gcmSeal(deriveExportKey(passphrase, salt, ExportKDFTime, ExportKDFMemoryKiB, ExportKDFThreads),
		plaintext, exportAAD(ExportEnvelopeVersion))
	if err != nil {
		return nil, err
	}
	env := exportEnvelope{
		Format:     ExportEnvelopeFormat,
		Version:    ExportEnvelopeVersion,
		KDF:        ExportKDF,
		Salt:       base64.StdEncoding.EncodeToString(salt),
		Time:       ExportKDFTime,
		MemoryKiB:  ExportKDFMemoryKiB,
		Threads:    ExportKDFThreads,
		Ciphertext: base64.StdEncoding.EncodeToString(sealed),
	}
	return json.Marshal(env)
}

// OpenExportEnvelope 校验并解密 SealExportEnvelope 的输出。
// 口令错误、密文被篡改或信封字段被替换统一返回 ErrDecrypt / ErrEnvelopeInvalid，
// 不区分具体原因，避免给暴力试错提供反馈。
func OpenExportEnvelope(passphrase string, envelope []byte) ([]byte, error) {
	if err := ValidateExportPassphrase(passphrase); err != nil {
		return nil, err
	}
	var env exportEnvelope
	if err := json.Unmarshal(envelope, &env); err != nil {
		return nil, ErrEnvelopeInvalid
	}
	if env.Format != ExportEnvelopeFormat || env.Version != ExportEnvelopeVersion || env.KDF != ExportKDF {
		return nil, ErrEnvelopeUnsupported
	}
	if env.Time == 0 || env.Time > exportKDFTimeMax ||
		env.MemoryKiB < 8192 || env.MemoryKiB > exportKDFMemoryKiBMax ||
		env.Threads == 0 || env.Threads > exportKDFThreadsMax ||
		len(env.Ciphertext) < base64.StdEncoding.EncodedLen(NonceSize+TagSize) {
		return nil, ErrEnvelopeInvalid
	}
	salt, err := base64.StdEncoding.DecodeString(env.Salt)
	if err != nil || len(salt) < 8 {
		return nil, ErrEnvelopeInvalid
	}
	sealed, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return nil, ErrEnvelopeInvalid
	}
	key := deriveExportKey(passphrase, salt, env.Time, env.MemoryKiB, env.Threads)
	return gcmOpen(key, sealed, exportAAD(env.Version))
}

// IsEncryptedExport 判断文件是否为加密导出信封（只解析格式头，不做解密）。
// 明文导出文件与任意其他 JSON 均返回 false。
func IsEncryptedExport(raw []byte) bool {
	trimmed := bytes.TrimSpace(raw)
	if !bytes.HasPrefix(trimmed, []byte("{")) {
		return false
	}
	var probe struct {
		Format string `json:"format"`
	}
	if json.Unmarshal(trimmed, &probe) != nil {
		return false
	}
	return probe.Format == ExportEnvelopeFormat
}
