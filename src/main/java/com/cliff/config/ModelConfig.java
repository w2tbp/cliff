package com.cliff.config;

import com.cliff.ai.domain.ModelEndpointGuard;
import java.net.InetAddress;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Configuration
public class ModelConfig {
    @Bean
    ModelEndpointGuard modelEndpointGuard() {
        return new ModelEndpointGuard(InetAddress::getAllByName, false);
    }
}
