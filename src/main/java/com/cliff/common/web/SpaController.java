package com.cliff.common.web;

import org.springframework.stereotype.Controller;
import org.springframework.web.bind.annotation.GetMapping;

@Controller
public class SpaController {
    @GetMapping({"/login", "/books/{bookId}"})
    public String spa() {
        return "forward:/index.html";
    }
}
