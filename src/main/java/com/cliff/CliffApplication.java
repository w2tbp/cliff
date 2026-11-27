package com.cliff;

import com.cliff.config.CliffProperties;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.boot.autoconfigure.security.servlet.UserDetailsServiceAutoConfiguration;
import org.springframework.boot.context.properties.EnableConfigurationProperties;

@SpringBootApplication(exclude = UserDetailsServiceAutoConfiguration.class)
@EnableConfigurationProperties(CliffProperties.class)
public class CliffApplication {
    public static void main(String[] args) {
        SpringApplication.run(CliffApplication.class, args);
    }
}
