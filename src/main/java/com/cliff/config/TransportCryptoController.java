package com.cliff.config;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/v1/crypto")
public class TransportCryptoController {
    private final TransportCrypto crypto;

    public TransportCryptoController(TransportCrypto crypto) {
        this.crypto = crypto;
    }

    @GetMapping("/params")
    TransportCrypto.CryptoParams params() {
        return crypto.params();
    }
}
