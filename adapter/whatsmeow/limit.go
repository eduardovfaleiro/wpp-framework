package whatsmeow

import "net/http"

// encryptionOverhead é a folga para o que a criptografia acrescenta ao arquivo.
const encryptionOverhead = 64

// limitedHTTPClient interrompe respostas maiores que maxSize. O tamanho que vem na
// mensagem é informado por quem enviou e pode ser falso; aqui vale o que chega.
func limitedHTTPClient(maxSize uint64) *http.Client {
	return &http.Client{Transport: limitedTransport{maxBytes: int64(maxSize) + encryptionOverhead}}
}

type limitedTransport struct {
	maxBytes int64
}

func (t limitedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	resp.Body = http.MaxBytesReader(nil, resp.Body, t.maxBytes)
	return resp, nil
}
