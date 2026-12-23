package tui

type highlightCase struct {
	lang, code, want string
}

var highlightCases = []highlightCase{
	{"go", `package main

import "fmt"

// Greet says hello.
type Server struct {
	Name string
	cfg  *Config
}

func (s *Server) Greet(w http.ResponseWriter, n int) error {
	msg := fmt.Sprintf("hi %s\n", s.Name)
	r := 'x'
	x := []Item{{ID: 0x1F, Rate: 1.5e-3}}
	return nil
}`, `package=k import=k "fmt"=s //=c hello.=c type=k Server=T struct=k Name=. string=t *=m Config=t func=k Server=t Greet=F http=. ResponseWriter=t int=t error=t fmt=. Sprintf=f "hi=s \n=n s=. Name=. 'x'=s Item=t 0x1F=n 1.5e-3=n return=k nil=n`},

	{"rust", `#[derive(Debug, Clone)]
pub struct Parser<'a> {
    input: &'a str,
}

impl<'a> Parser<'a> {
    /* outer /* inner */ still */
    pub fn new(input: &'a str) -> Self {
        let c = '\n';
        let raw = r#"say "hi" \n"#;
        println!("{} {}", input, 1_000u64);
        Some(Vec::new()).await
    }
}`, `#[=m derive=f Debug=t pub=k struct=k Parser=T 'a=l input=. str=t impl=k Parser=t /*=c inner=c still=c */=c fn=k new=F Self=t let=k '=s \n=n '=s r#"say=s \n"#=s println!=f "{}=s 1_000u64=n Some=t Vec=t ::=m new=f await=k`},

	{"javascript", "import { readFile } from 'fs/promises'\n\nconst from = 1\nasync function load(path) {\n  const re = /ab+\\/c[/]/gi, half = total / 2 / n\n  const msg = `file ${path.join(\"a\", `x${n}`)} done`\n  return Array.from(await readFile(path)) // ok\n}\nclass Store extends Map { get size() { return this.n ?? null } }\n",
		"import=k from=k 'fs/promises'=s const=k from=. 1=n async=k function=k load=F /ab+\\/c[/]/gi=s total=. /=m 2=n ˋfile=s ${=m path=. join=f \"a\"=s ˋx=s ${=m n=. }=m ˋ=s done=s ˋ=s return=k Array=t from=f await=k readFile=f //=c ok=c class=k Store=T extends=k Map=t get=k size=f this=n null=n"},

	{"typescript", `interface User<T = unknown> {
  readonly id: number
  type: 'admin' | 'guest'
}
@Component({ selector: 'app' })
export class Repo implements Store {
  private items: User[] = []
  find = <T,>(id: number): T | undefined => this.items.find(u => u.id === id)
}
const x = <number>value`, `interface=k User=T unknown=t readonly=k number=t type=. 'admin'=s @Component=f selector=. 'app'=s export=k class=k Repo=T implements=k Store=t private=k User=t number=t T=t undefined=n this=n find=f <=m number=t value=.`},

	{"tsx", `export function Card<T,>({ title, items }: Props) {
  if (items.length < 1) return <Empty />
  return (
    <div className="card" onClick={() => open(title)}>
      {/* heading */}
      <h2>{title} &amp; co</h2>
      <>
        {items.map(i => <Row key={i.id} {...i} />)}
      </>
    </div>
  )
}
const after = 1`, `function=k Card=F Props=t <=m 1=n return=k <=m Empty=t />=m <=m div=k className=f "card"=s onClick=f open=f title=. /*=c heading=c */=c h2=k title=. &amp;=n co=. h2=k map=f Row=t key=f id=. />=m div=k >=m const=k after=. 1=n`},

	{"java", `package com.acme;

/** Greets. */
@Service
public final class Greeter<T> extends Base implements Runnable {
    private static final int MAX = 10;
    String block = """
        hi "there"
        """;

    @Override
    public void run() {
        var list = new ArrayList<String>(MAX);
        System.out.println('a' + list.size() + 10L);
    }
}`, `package=k /**=c @Service=f public=k final=k class=k Greeter=T extends=k Base=t int=t MAX=. 10=n String=t """=s hi=s """=s @Override=f void=t run=F var=k new=k ArrayList=t String=t MAX=. System=t println=f 'a'=s size=f 10L=n`},

	{"kotlin", `data class User(val name: String, val age: Int = 0)

fun <T> List<T>.second(): T? = if (size > 1) this[1] else null

fun main() {
    val u = User("Ann")
    println("hi ${u.name.uppercase()} $u") /* a /* b */ c */
    val raw = """
      $u
    """.trimIndent()
}`, `data=k class=k User=T val=k String=t Int=t 0=n fun=k List=t second=F if=k this=n else=k null=n fun=k main=F val=k User=t "Ann"=s println=f "hi=s ${=m name=. uppercase=f $u=t "=s /*=c c=c */=c """=s $u=t """=s trimIndent=f`},

	{"swift", `import SwiftUI

struct Row: View {
    @State private var count = 0
    let title: String
    var body: some View {
        #if DEBUG
        Text("\(title): \(count + 1)") // label
        #endif
        List { ForEach(0..<3) { Text(#"raw \n"#) } }
    }
    func get(_ x: Double?) -> Bool { guard x != nil else { return false }; return true }
}`, `import=k struct=k Row=T View=t @State=f private=k var=k 0=n let=k String=t some=k View=t #if=k Text=t "=s \(=m title=. )=m :=s count=. 1=n //=c #endif=k List=t ForEach=t 0=n 3=n Text=t #"raw=s \n"#=s func=k get=F Double=t Bool=t guard=k nil=n false=n true=n`},

	{"c", `#include <stdio.h>
#define MAX(a, b) ((a) > (b) ? (a) : (b))

typedef struct node { struct node *next; size_t len; } node_t;

static char *dup(const char *s) {
    struct tm now;
    if (!s) return NULL; /* none */
    printf("%s\n", s);
    return strdup(s) + 0x10u + 'a';
}`, `#include=k <stdio.h>=s #define=k MAX=F typedef=k struct=k node=T struct=k node=t size_t=t node_t=t static=k char=t dup=F const=k struct=k tm=t now=. if=k return=k NULL=n /*=c */=c printf=f "%s=s \n=n "=s return=k strdup=f 0x10u=n 'a'=s`},

	{"c++", `template <typename T>
class Stack final : public Base {
public:
    [[nodiscard]] auto size() const -> std::size_t { return items_.size(); }
    void push(T &&item) override { items_.emplace_back(std::move(item)); }
private:
    std::vector<T> items_{1'000'000};
    const char *re = R"(a "quoted" \d)";
};
enum class Color : uint8_t { Red, Green };`, `template=k typename=k T=t class=k Stack=T final=k public=k nodiscard=f auto=k size=f const=k size_t=t return=k size=f void=t push=F T=t override=k emplace_back=f move=f private=k vector=. T=t 1'000'000=n const=k char=t R"(a=s \d)"=s enum=k class=k Color=T uint8_t=t Red=t`},

	{"csharp", `using System.Linq;

namespace Acme;

[Serializable]
public record User(string Name)
{
    public async Task<List<int>> Load(HttpClient http)
    {
        var path = @"C:\tmp\""x""";
        var msg = $"hi {Name,-10:N2} {{}}";
        #region data
        return await http.GetAsync(path).Select(x => x.Value);
    }
}`, `using=k System=t namespace=k Serializable=f public=k record=k User=T string=t public=k async=k Task=t List=t int=t Load=F HttpClient=t var=k @"C:\tmp\=s ""=n x=s ""=n "=s var=k $"hi=s {=m Name=. -=m 10=n :N2=s }=m {{}}=n "=s #region=k return=k await=k GetAsync=f Select=f Value=.`},

	{"scala", `package acme
sealed trait Shape
case class Circle(r: Double) extends Shape
object Main {
  def area(s: Shape): Double = s match {
    case Circle(r) => math.Pi * r * r
  }
  val msg = s"area ${area(Circle(2.0))} $x" // done
}`, `package=k sealed=k trait=k Shape=T case=k class=k Circle=T Double=t extends=k Shape=t object=k Main=T def=k area=F match=k case=k Circle=t val=k s"area=s ${=m area=f Circle=t 2.0=n $x=t "=s //=c`},

	{"dart", `import 'package:flutter/material.dart';

class Home extends StatelessWidget {
  @override
  Widget build(BuildContext context) {
    final name = 'Ann';
    print('hi $name ${name.length}' r'\n $x');
    return const Text("""multi""");
  }
}`, `import=k 'package:flutter/material.dart'=s class=k Home=T extends=k StatelessWidget=t @override=f Widget=t build=F BuildContext=t final=k 'Ann'=s print=f 'hi=s $name=t ${=m length=. '=s r'\n=s $x'=s return=k const=k Text=t """multi"""=s`},

	{"php", `<?php
namespace App;

#[Route('/users')]
final class UserController extends Controller
{
    public function show(int $id): ?User
    {
        // find it
        $sql = <<<SQL
        SELECT * FROM users WHERE id = $id
        SQL;
        return User::find($id) ?: null; # done
    }
}`, `<?php=k namespace=k #[=m Route=f '/users'=s final=k class=k UserController=T extends=k public=k function=k show=F int=t $id=t User=t //=c it=c $sql=t <<<=m SQL=k SELECT=s $id=t SQL=k return=k User=t ::=m find=f null=n #=c done=c`},

	{"zig", `const std = @import("std");

pub fn main() !void {
    var total: u64 = 0;
    const text =
        \\first "line"
    ;
    for (0..10) |i| total += i; // sum
    std.debug.print("{d}\n", .{total});
}`, `const=k @import=f "std"=s pub=k fn=k main=F void=t var=k u64=t 0=n const=k \\first=s "line"=s for=k 0=n 10=n //=c print=f "{d}=s \n=n "=s`},

	{"protobuf", `syntax = "proto3";
package acme.v1;

message User {
  string name = 1;
  repeated int64 ids = 2; // ids
}

service Users {
  rpc Get(GetRequest) returns (User);
}`, `syntax=k "proto3"=s package=k message=k User=T string=t 1=n repeated=k int64=t 2=n //=c service=k Users=T rpc=k Get=F GetRequest=t returns=k User=t`},

	{"solidity", `// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

contract Vault is Ownable {
    mapping(address => uint256) public balances;
    event Deposit(address indexed from, uint256 amount);

    function deposit() external payable {
        require(msg.value > 1 ether, "too small");
        emit Deposit(msg.sender, msg.value);
    }
}`, `//=c pragma=k solidity=. 0.8=n contract=k Vault=T is=k Ownable=t mapping=k address=t uint256=t public=k event=k Deposit=F address=t function=k deposit=F external=k payable=k require=f 1=n ether=n "too=s emit=k Deposit=t`},

	{"graphql", `# users
query Users($first: Int = 10, $after: ID) {
  users(first: $first, after: $after) @include(if: true) {
    id
  }
}
type User implements Node {
  "name"
  name: String!
}`, `#=c users=c query=k Users=F $first=t Int=t 10=n ID=t @include=f true=n type=k User=T implements=k Node=t "name"=s String=t`},

	{"terraform", `# web server
resource "aws_instance" "web" {
  count         = var.enabled ? 2 : 0
  ami           = data.aws_ami.id
  instance_type = "t3.${var.size}"
  tags = merge(local.tags, { Name = "web" })
  user_data = <<-EOT
    echo ${var.name}
  EOT
  lifecycle {
    ignore_changes = [ami] // keep
  }
}`, `#=c resource=k "aws_instance"=s count=f 2=n 0=n ami=f instance_type=f "t3.=s ${=m var=. size=. }=m "=s merge=f Name=. "web"=s user_data=f <<-=m EOT=k echo=s var=. EOT=k lifecycle=k ignore_changes=f //=c keep=c`},

	{"prisma", `datasource db {
  provider = "postgresql"
  url      = env("DATABASE_URL")
}

model User {
  id    Int     @id @default(autoincrement())
  email String  @unique // login
  @@index([email])
}`, `datasource=k db=T provider=f "postgresql"=s url=f env=f model=k User=T id=. Int=t @id=f @default=f autoincrement=f email=. String=t @unique=f //=c @@index=f`},

	{"python", `from dataclasses import dataclass

@dataclass(frozen=True)
class User:
    """A user.

    Has a name.
    """
    name: str = "x"
    age: int = 0

    def greet(self, type="a") -> None:
        match = re.match(r"\d+\"", self.name)
        print(f"hi {self.name!r:>10} {{x}} {len(self.name) + 1_000}")  # out
        match type:
            case "a" if True:
                pass`, `from=k import=k @dataclass=f True=n class=k User=T """A=s name.=s """=s str=t "x"=s int=t 0=n def=k greet=F self=n type=. None=n match=. re=. match=f r"\d+\""=s self=n print=f f"hi=s {=m self=n !r=m :>10=s }=m {{=n }}=n {=m len=f 1_000=n }=m "=s #=c match=k type=. case=k "a"=s if=k True=n pass=k`},

	{"ruby", `require "json"

module Acme
  class User < Base
    attr_reader :name, :age

    def initialize(name:, age: 0)
      @name = name
    end

    def self.find?(id)
      sql = <<~SQL
        SELECT * FROM users WHERE id = #{id.to_i}
      SQL
      puts "found #{id} in #{%w[a b].join}" if id =~ /^\d+$/ # ok
    end
  end
end
=begin
notes
=end
x = 1`, `require=k "json"=s module=k Acme=T class=k User=T Base=t attr_reader=k :name=n def=k initialize=F name:=n age:=n 0=n @name=t end=k def=k self=n find?=F <<~=m SQL=k SELECT=s #{=m id=. to_i=. }=m SQL=k puts=. "found=s #{=m id=. }=m %w[a=s join=. if=k /^\d+$/=s #=c =begin=c notes=c =end=c x=. 1=n`},

	{"elixir", `defmodule Acme.User do
  @moduledoc """
  A user.
  """
  use GenServer

  def greet(%{name: name}, opts \\ []) do
    case Map.get(opts, :lang) do
      nil -> "hi #{name}" # default
      _ -> ~r/^\w+$/i
    end
  end
end`, `defmodule=k Acme=t User=T do=k @moduledoc=f """=s user.=s """=s use=k GenServer=t def=k greet=F name:=n case=k Map=t get=f :lang=n nil=n "hi=s #{=m name=. }=m "=s #=c ~r/^\w+$/i=s end=k`},

	{"haskell", `{- outer {- inner -} still -}
module Main (main) where

import qualified Data.Map as M

-- | A shape.
data Shape = Circle Double | Square Double

area :: Shape -> Double
area (Circle r) = pi * r ^ 2
area' xs = foldl' (+) 0 xs

main = putStrLn ("area: " ++ show (area (Circle 1.5)) ++ ['c'])`, `{-=c inner=c still=c -}=c module=k Main=t where=k import=k qualified=k Data=t Map=t as=k M=t --=c shape.=c data=k Shape=T Circle=t Double=t area=F Shape=t Double=t area=. Circle=t 2=n area'=. foldl'=. 0=n "area:=s "=s Circle=t 1.5=n 'c'=s`},

	{"ocaml", `(* a (* nested *) comment *)
open Printf

type shape = Circle of float | Unit

let rec length = function
  | [] -> 0
  | _ :: t -> 1 + length t

let area (s : shape) : float =
  match s with Circle r -> 3.14 *. r | Unit -> 'u' |> ignore; 0.

let pair : 'a list -> int = fun _ -> List.length [] in printf "%d\n" 1`, `(*=c nested=c comment=c *)=c open=k type=k shape=T Circle=t of=k float=t let=k rec=k length=. function=k 0=n 1=n let=k area=F float=t match=k with=k Circle=t 3.14=n 'u'=s let=k pair=. 'a=t list=t int=t fun=k List=t "%d=s \n=n "=s 1=n`},

	{"lua", `local json = require("json")
--[==[ long
comment ]==]
local M = {}

function M.greet(self, name)
  local s = [[hi
there]] .. name
  for i = 1, #name do print(s, i, 0xff) end -- loop
  return nil
end`, `local=k require=f "json"=s --[==[=c comment=c ]==]=c local=k function=k M=. greet=F self=n local=k [[hi=s there]]=s for=k 1=n do=k print=f 0xff=n end=k --=c return=k nil=n end=k`},

	{"r", `library(dplyr)

# summarise
top_users <- function(df, n = 10L) {
  df %>% filter(age > 18, !is.na(name)) |> head(n)
}
x <- c(TRUE, NA, r"(a\b)", 'q', 1e-3)`, `library=k #=c summarise=c top_users=F function=k 10L=n filter=f 18=n is.na=f head=f c=f TRUE=n NA=n r"(a\b)"=s 'q'=s 1e-3=n`},

	{"julia", `module Shapes
#= block #= nested =# =#
struct Circle <: Shape
    r::Float64
end

function area(c::Circle)::Float64
    @assert c.r > 0 "bad $(c.r)"
    return pi * c.r^2
end
v = A'; ch = 'x'; s = :sym
end`, `module=k Shapes=T #==c nested=c =#=c struct=k Circle=T Shape=t Float64=t end=k function=k area=F Circle=t Float64=t @assert=f 0=n "bad=s $(=m c=. )=m "=s return=k pi=n 2=n end=k '=m 'x'=s :sym=n end=k`},

	{"perl", `use strict;

=head1 NAME
docs
=cut

sub greet {
    my ($name, @rest) = @_;
    my %seen;
    $name =~ s/^\s+|\s+$//g;
    my @w = qw(a b);
    print "hi $name\n" if $name =~ /^\w+$/; # ok
    return $#rest / 2;
}`, `use=k =head1=c docs=c =cut=c sub=k greet=F my=k $name=t @rest=t @_=t %seen=t $name=t s/^\s+|\s+$//g=s qw(a=s b)=s "hi=s $name=t \n=n "=s if=k /^\w+$/=s #=c return=k $#rest=t 2=n`},

	{"sql", `-- active users
CREATE TABLE IF NOT EXISTS users (
  id BIGSERIAL PRIMARY KEY,
  name text NOT NULL DEFAULT 'it''s'
);

SELECT u.name, count(*) AS n FROM users u
WHERE u.created_at > now() - interval '1 day' AND u.id = $1
GROUP BY u.name; /* done */`, `--=c CREATE=k TABLE=k IF=k NOT=k EXISTS=k users=T BIGSERIAL=t PRIMARY=k text=t NULL=n DEFAULT=k 'it=s ''=n s'=s SELECT=k u=. count=f AS=k FROM=k WHERE=k now=f interval=t '1=s $1=t GROUP=k BY=k /*=c */=c`},

	{"plpgsql", `CREATE OR REPLACE FUNCTION bump(x int) RETURNS int AS $$
BEGIN
  RETURN x + 1;
END;
$$ LANGUAGE plpgsql;`, `CREATE=k FUNCTION=k bump=F int=t RETURNS=k int=t $$=m BEGIN=k RETURN=k 1=n END=k $$=m LANGUAGE=k`},

	{"clojure", `(ns acme.core (:require [clojure.string :as str]))

;; greet
(defn greet
  "Says hi."
  [name]
  (when-not (str/blank? name)
    (println (str "hi " name \! 42 nil))))
'(a b c)`, `ns=k :require=n :as=n ;;=c defn=k greet=F "Says=s when-not=k str/blank?=f println=f str=f "hi=s \!=n 42=n nil=n a=.`},

	{"lisp", `(defun square (x)
  "Squares X."
  (* x x))
(define (cube y) (* y y y)) #| block |#
(mapcar (lambda (n) (1+ n)) xs)`, `defun=k square=F x=. "Squares=s define=k cube=F #|=c |#=c lambda=k n=. 1+=.`},

	{"bash", `#!/usr/bin/env bash
set -euo pipefail
NAME="${1:-world}"
export PATH=$HOME/bin:$PATH

greet() {
  local msg="hello $NAME, it is $(date +%H) o'clock"
  echo "$msg" | tee -a log.txt 2>&1 # print
}

for f in *.txt; do
  [[ -f "$f" ]] && cat <<EOF >> out.txt
File: $f
EOF
done
case $1 in
  start|stop) sudo systemctl "$1" app ;;
  *) echo 'usage: a#b http://x#y' ; exit 1 ;;
esac`, `#!/usr/bin/env=c set=k -euo=t NAME=t "=s ${=m 1=t :-=m world=. }=m "=s export=k PATH=t $HOME=t $PATH=t greet=F local=k msg=t "hello=s $NAME=t $(=m date=f )=m o'clock"=s echo=k "=s $msg=t "=s tee=f -a=t 2=n #=c for=k in=k do=k -f=t cat=f <<=m EOF=k File:=s $f=t EOF=k done=k case=k $1=t in=k start=. stop=. sudo=f systemctl=f "=s $1=t "=s echo=k 'usage:=s http://x#y'=s exit=k 1=n esac=k`},

	{"fish", `function greet -a name
    set -l msg "hi $name"
    if test -n "$msg"; and true
        echo $msg
    end
end`, `function=k greet=F -a=t set=k -l=t "hi=s $name=t "=s if=k test=k -n=t and=k true=n echo=k $msg=t end=k end=k`},

	{"console", `$ npm install left-pad
added 1 package in 2s
$ docker run --rm \
> -e KEY=1 alpine echo "hi"
hi
user@host:~/app$ ls -la | grep go
total 8
# not a prompt here`, `$=m npm=f install=. added=. 1=. $=m docker=f --rm=t >=m -e=t echo=. "hi"=s hi=. $=m ls=f -la=t grep=f total=. 8=. #=. not=.`},

	{"shell-session", `# apt update
Reading package lists... Done
# ls /tmp
file`, `#=m apt=f update=. Reading=. Done=. #=m ls=f file=.`},

	{"powershell", `<# help #>
function Get-Greeting {
    param([string]$Name = "world", [switch]$Loud)
    if ($Loud -and $Name -ne $null) { Write-Output "HI $($Name.ToUpper())" }
    else { Write-Host 'hi' $env:PATH } # done
}`, `<#=c #>=c function=k Get-Greeting=F param=k string=t $Name=t "world"=s switch=t $Loud=t if=k $Loud=t -and=k $Name=t -ne=k $null=n Write-Output=f "HI=s $(=m $Name=t ToUpper=f )=m "=s else=k Write-Host=f 'hi'=s $env:PATH=t #=c`},

	{"dockerfile", `# syntax=docker/dockerfile:1
FROM node:18-alpine AS build
ARG VERSION=1
ENV NODE_ENV=production PATH=/app/bin:$PATH
WORKDIR /app
COPY --from=deps ["a.json", "./"]
RUN apk add --no-cache git && \
    # tools
    echo "v$VERSION" > /etc/v
HEALTHCHECK --interval=5s CMD curl -f http://localhost || exit 1
CMD ["node", "server.js"]`, `#=c FROM=k AS=k ARG=k VERSION=f 1=n ENV=k NODE_ENV=f PATH=f $PATH=t WORKDIR=k COPY=k --from=t deps=. "a.json"=s RUN=k apk=f add=. --no-cache=t &&=m #=c tools=c echo=k "v=s $VERSION=t "=s HEALTHCHECK=k --interval=t CMD=k curl=f -f=t exit=k 1=n CMD=k "node"=s`},

	{"makefile", `# build
CC ?= gcc
SRCS := $(wildcard src/*.c) \
        main.c
.PHONY: all clean
all: app

app: $(SRCS:.c=.o)
	$(CC) -o $@ $^ $(LDFLAGS)
ifeq ($(DEBUG),1)
	@echo "debug $$HOME" # say
endif`, `#=c CC=t ?==m gcc=. SRCS=t :==m wildcard=k main.c=. .PHONY=k all=. all=F app=. app=F SRCS=t CC=t -o=t $@=t $^=t LDFLAGS=t ifeq=k DEBUG=t echo=k "debug=s $$HOME=t "=s #=c endif=k`},

	{"just", `set shell := ["bash", "-c"]
version := "1.0"

# release it
release tag=version: build
    echo "{{tag}}" && git tag v{{ tag }}`, `set=k shell=t "bash"=s version=t "1.0"=s #=c it=c release=F tag=. version=. build=. echo=k "{{tag}}"=s git=f {{=m tag=. }}=m`},

	{"nix", `{ pkgs ? import <nixpkgs> {}, lib }:
# shell
let
  name = "app-${toString 2}";
in pkgs.mkShell {
  inherit name;
  buildInputs = [ pkgs.go ./local ];
  shellHook = ''
    echo ''${HOME} ${name}
  '';
  enable = true;
}`, `import=k <nixpkgs>=s #=c let=k name=f "app-=s ${=m toString=. 2=n }=m "=s in=k mkShell=. inherit=k buildInputs=f ./local=s shellHook=f ''=s echo=s ''$=n ${=m name=. }=m ''=s enable=f true=n`},

	{"yaml", `%YAML 1.2
---
# deploy
name: build
on: [push, pull_request]
jobs:
  test:
    runs-on: &os ubuntu-latest
    env: {DEBUG: true, N: 3, "K": 'v'}
    steps:
      - uses: actions/checkout@v4
      - run: |
          echo "not: a key"
          # not a comment
        if: success() # ok
      - <<: *os
        tag: !Ref Thing
        date: 2024-01-31
        url: http://x.dev/#top
"quoted key": "multi
  line" # done`, `%YAML=c ---=m #=c name=f build=. on=f push=. jobs=f test=f runs-on=f &os=t ubuntu-latest=. env=f DEBUG=f true=n N=f 3=n "K"=f 'v'=s steps=f -=m uses=f actions/checkout@v4=. run=f |=m echo=s key"=s #=s comment=s if=f success()=. #=c <<=f *os=t tag=f !Ref=t Thing=. date=f 2024-01-31=n url=f http://x.dev/#top=. "quoted=f "multi=s line"=s #=c`},

	{"toml", `# config
title = "Example"
[server.http]
host = 'localhost'
ports = [8000,
  8001]
when = 1979-05-27T07:32:00Z
point = { x = 1.5, "y z" = -2 }
debug = false
[[items]]
text = """
two "lines"
"""`, `#=c title=f "Example"=s server.http=T host=f 'localhost'=s ports=f 8000=n 8001=n when=f 1979-05-27T07:32:00Z=n point=f x=f 1.5=n "y=f -2=n debug=f false=n items=T text=f """=s "lines"=s """=s`},

	{"json", `{
  // jsonc
  "name": "redline\n\u0041",
  "n": [1, -2.5e3, true, null],
  /* block */
  "nested": {"a": "b: c"},
  unquoted: 'x',
  ...
}`, `{=m //=c jsonc=c "name"=f "redline=s \n\u0041=n "=s "n"=f 1=n -2.5e3=n true=n null=n /*=c */=c "nested"=f "a"=f "b:=s c"=s unquoted=f 'x'=s ...=m`},

	{"ini", `; settings
[core]
editor = vim # inline
export TOKEN="abc $HOME"
url=http://x.dev/a?b=1
retries: 3
on=true
pa#ss=x#y`, `;=c core=T editor=f vim=. #=c export=k TOKEN=f "abc=s url=f http://x.dev/a?b=1=. retries=f 3=n on=f true=n pa#ss=f x#y=.`},

	{"css", `@import url("a.css");
:root { --gap: 8px; }
/* cards */
a.card:hover > .title::after,
#main[data-x="1"] ul {
  color: #ff00aa;
  margin: 0 auto -1.5em 50%;
  width: calc(100% - var(--gap)) !important;
  transition:
    color 0.2s ease;
}
@media (max-width: 600px) { .title { display: none } }
@keyframes spin { from { opacity: 0 } 50% { opacity: .5 } }`, `@import=k url=f "a.css"=s :root=f --gap=t 8px=n /*=c */=c a=k .card=t :hover=f .title=t ::after=f #main=t data-x=f "1"=s ul=k color=f #ff00aa=n margin=f 0=n auto=. -1.5em=n 50%=n width=f calc=f 100%=n var=f --gap=t !important=k transition=f color=. 0.2s=n @media=k max-width=f 600px=n .title=t display=f none=. @keyframes=k from=k opacity=f 0=n 50%=n opacity=f .5=n`},

	{"scss", `@use "sass:math";
$gap: 8px !default; // spacing
@mixin box($r: 4px) {
  .#{$name}-item {
    padding: $gap * 2;
    &:hover { color: red; }
    @include shadow($r);
  }
}`, `@use=k "sass:math"=s $gap=t 8px=n !default=k //=c spacing=c @mixin=k box=F $r=t 4px=n #{=m $name=t }=m padding=f $gap=t 2=n :hover=f color=f red=. @include=k shadow=f $r=t`},

	{"nginx", `# proxy
server {
    listen 443 ssl;
    server_name example.com www.example.com;
    location ~* \.(png|jpg)$ {
        proxy_set_header Host $host;
        add_header X-A "v ${uri}#x";
        gzip on;
        client_max_body_size 10m;
    }
}`, `#=c server=k listen=k 443=n ssl=. server_name=k example.com=. location=k ~*=m proxy_set_header=k Host=. $host=t add_header=k "v=s gzip=k on=n client_max_body_size=k 10m=n`},

	{"vim", `" settings
set number relativenumber
let g:mapleader = ","
nnoremap <leader>w :w<CR>
function! s:Trim() abort
  if &expandtab | echo 'tabs' | endif " note
endfunction`, `"=c settings=c set=k let=k g:mapleader=t ","=s nnoremap=k <leader>=n <CR>=n function!=k s:Trim=t if=k &expandtab=t echo=k 'tabs'=s endif=k "=c note=c endfunction=k`},

	{"latex", `% title
\documentclass[11pt]{article}
\begin{document}
Cost: 50\% of $x^2 + \alpha_1$ and \$5.
\[ \sum_{i=1}^{n} i \]
\section*{Intro} a~b
\end{document}`, `%=c \documentclass=k [=m \begin=k document=t Cost:=. \%=n $=s x=. ^=m 2=n \alpha=f _=m 1=n $=s \$=n \[=s \sum=f n=. \]=s \section*=k Intro=. ~=m \end=k document=t`},

	{"html", `<!DOCTYPE html>
<!-- page -->
<html lang="en">
<style media="screen">
  body { margin: 0 }
</style>
<body class=wide data-n='1'>
  <p>5 &lt; 6 and it's <b>bold</b></p>
  <script>
    const tag = "<div>"; // </p>
  </script>
  <script type="application/json">{"a": 1}</script>
</body>
</html>`, `<!=m DOCTYPE=k <!--=c page=c -->=c <=m html=k lang=f "en"=s style=k media=f body=k margin=f 0=n </=m style=k body=k class=f wide=s data-n=f '1'=s p=k 5=. &lt;=n it's=. b=k script=k const=k "<div>"=s //=c </p>=c </=m script=k type=f "a"=f 1=n </=m script=k html=k`},

	{"xml", `<?xml version="1.0"?>
<ns:items count="2">
  <![CDATA[ <raw> & ]]>
  <item id="a"/>
</ns:items>`, `<?=m xml=k version=f "1.0"=s ns:items=k count=f "2"=s <![CDATA[=m <raw>=s ]]>=s item=k id=f "a"=s />=m </=m ns:items=k`},

	{"vue", `<template>
  <li v-for="x in items" :key="x.id" @click="pick(x)">{{ x.name | upper }} items</li>
</template>
<script setup lang="ts">
const n: number = 1
</script>
<style lang="scss" scoped>
$c: red; // c
</style>`, `template=k li=k v-for=f "x=s :key=f @click=f {{=m x=. name=. upper=. }}=m items=. script=k setup=f lang=f "ts"=s const=k number=t 1=n </=m script=k style=k $c=t //=c style=k`},

	{"svelte", `<script>
  let count = 0
</script>
{#if count > 1}
  <button on:click={() => count++}>{count} times</button>
{:else}
  <Widget {count} />
{/if}`, `let=k 0=n </=m script=k {=m #if=k count=. 1=n button=k on:click=f {=m count=. {=m count=. }=m times=. :else=k Widget=k count=. /if=k`},

	{"groovy", `plugins { id 'java' }
def name = "x ${project.name}" // n
class A implements B { String run(int n) { return 'y' } }`, `id=. 'java'=s def=k "x=s ${=m project=. name=. }=m "=s //=c class=k A=T implements=k B=t String=t run=f int=t return=k 'y'=s`},

	{"objective-c", `#import <Foundation/Foundation.h>
@interface User : NSObject
- (NSString *)name; // n
@end
int main(void) { BOOL ok = YES; NSLog(@"%d", ok); return 0; }`, `#import=k <Foundation/Foundation.h>=s NSString=t //=c int=t main=F void=t BOOL=t YES=n NSLog=f "%d"=s return=k 0=n`},

	{"go", "func Map[T any](s []T, f func(T) U) []U {", `func=k Map=F T=t any=t T=t func=k T=t U=t U=t`},

	{"javascript", "export default class extends React.Component {}\nconst o = { class: 'x', default: 1, if: 2 }", `export=k default=k class=k extends=k React=t Component=t class=. 'x'=s default=. 1=n if=. 2=n`},

	{"makefile", "export PATH := $(PWD)/bin\noverride CFLAGS += -O2", `export=k PATH=t :==m PWD=t override=k CFLAGS=t`},

	{"objc", "@implementation User\n@property (nonatomic) NSString *s;\nx = @\"hi\";\n@end", `@implementation=k User=t @property=k NSString=t "hi"=s @end=k`},

	{"php", "<ul>\n<?php foreach ($items as $item) { ?>\n  <li><?= $item ?></li>\n<?php } ?>\n</ul>", `<=m ul=k <?php=k foreach=k $items=t ?>=k <=m li=k <?=k $item=t ?>=k </=m li=k <?php=k }=m ?>=k </=m ul=k`},

	{"sh", "echo \"cost: $'s, $ 5\" $'a\\n' x$", `echo=k "cost:=s $'s,=s $=s 5"=s $'a=s \n=n '=s x=.`},

	{"dockerfile", "LABEL about=\"one \\\n  two\" x=1", `LABEL=k about=f "one=s two"=s x=f 1=n`},

	{"diff-toml", "@@ -1 +1 @@\n a = [\n@@ -9 +9 @@\n [table]", `@@=k @@=k a=f ==m [=m @@=k @@=k [=m table=T ]=m`},

	{"markdown", "# Title\n\n- see [docs](a.md) and `code`\n> quote\n```go\nfunc x() {}\n```\n| a | [b\n",
		"#=G Title=G -=g see=. [docs]=f (a.md)=o ˋcodeˋ=d >=k ```go=o func=s ```=o |=o a=. |=o [b=."},

	{"diff", `diff --git a/x b/x
--- a/x
+++ b/x
@@ -1,2 +1,2 @@
-old
+new
 same`, `diff=B --git=B ---=B +++=B @@=k -old=- +new=+ same=m`},

	{"diff-go", `--- a/x.go
+++ b/x.go
@@ -1,4 +1,4 @@
 func main() {
-	/* old
-	   gone */ return 1
+	x := "new" // why
 }
@@ -9 +9 @@
-- a comment in sql style
+var y = 2`, `---=B +++=B @@=k func=k main=F -=R /*=c old=c -=R gone=c */=c return=k 1=n +=Q "new"=s //=c @@=k @@=k -=R +=Q var=k 2=n`},
}
