package httpapi

import (
    "encoding/json"
    "errors"
    "github.com/dawoodalbarakani/momken-terminal/services/api/internal/secretbox"
)

type agentJobPayload struct {
    Command string `json:"command"`
    Environment map[string]string `json:"environment,omitempty"`
}
type encryptedAgentJobPayload struct {
    Command string `json:"command"`
    EncryptedEnvironment map[string]string `json:"encrypted_environment,omitempty"`
}

func encryptAgentJobPayload(key []byte, command string, environment map[string]string) (json.RawMessage, error) {
    if len(key) != 32 { return nil, errors.New("secrets vault is not configured") }
    encrypted := encryptedAgentJobPayload{Command: command}
    if len(environment) > 0 {
        encrypted.EncryptedEnvironment = make(map[string]string, len(environment))
        for name, value := range environment {
            cipher, err := secretbox.Encrypt(key, value)
            if err != nil { return nil, errors.New("could not protect Agent job secrets") }
            encrypted.EncryptedEnvironment[name] = cipher
        }
    }
    data, err := json.Marshal(encrypted)
    return data, err
}
func decryptAgentJobPayload(key []byte, data []byte) (agentJobPayload, error) {
    var encrypted encryptedAgentJobPayload
    if err := json.Unmarshal(data, &encrypted); err != nil { return agentJobPayload{}, errors.New("invalid Agent job payload") }
    out := agentJobPayload{Command: encrypted.Command}
    if len(encrypted.EncryptedEnvironment) > 0 {
        if len(key) != 32 { return agentJobPayload{}, errors.New("secrets vault is not configured") }
        out.Environment = make(map[string]string, len(encrypted.EncryptedEnvironment))
        for name, cipher := range encrypted.EncryptedEnvironment {
            value, err := secretbox.Decrypt(key, cipher)
            if err != nil { clear(out.Environment); return agentJobPayload{}, errors.New("Agent job secret could not be decrypted") }
            out.Environment[name] = value
        }
    }
    return out, nil
}
func redactAgentJobResult(output, taskError string, environment map[string]string) (string, string) {
    return redactSecretValues(output, environment), redactSecretValues(taskError, environment)
}
